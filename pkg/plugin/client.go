package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/KairoX-DB/kairox-grafana-connector/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
)

const (
	apiBasePath      = "/api/v1"
	maxResponseBytes = 64 << 20
	userAgent        = "kairox-grafana-datasource"

	// partialHeader is set by KairoX when storage was unavailable and only
	// write-ahead-log data was returned.
	partialHeader = "X-Kairox-Partial"
	// slotTimeoutMessage is the beginning of the 503 message KairoX sends when
	// no query slot freed up within its queue timeout.
	slotTimeoutMessage = "too many queries are running"
)

// apiError is an error answered by the KairoX HTTP API.
type apiError struct {
	StatusCode int
	Messages   []string
}

func (e *apiError) Error() string {
	detail := strings.Join(e.Messages, "; ")
	if detail == "" {
		return fmt.Sprintf("KairoX returned HTTP %d (%s)", e.StatusCode, http.StatusText(e.StatusCode))
	}
	return fmt.Sprintf("KairoX returned HTTP %d: %s", e.StatusCode, detail)
}

// isBusy reports whether a 503 means that all query slots were taken.
func (e *apiError) isBusy() bool {
	for _, message := range e.Messages {
		if strings.Contains(strings.ToLower(message), slotTimeoutMessage) {
			return true
		}
	}
	return false
}

// friendlyError adds a hint to common KairoX errors without hiding its message.
func friendlyError(err error) string {
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return apiErr.Error() + ". Check the authentication settings of the data source."
		case http.StatusForbidden:
			return apiErr.Error() + ". The configured credentials need read access to these metrics."
		case http.StatusNotFound:
			return apiErr.Error() + ". Check that the data source URL points to the root of the KairoX server."
		case http.StatusConflict:
			return apiErr.Error() + ". The query was cancelled on the KairoX server (for example by an administrator); run it again if you still need it."
		case http.StatusServiceUnavailable:
			if apiErr.isBusy() {
				return "KairoX is busy: all query slots are in use, try again (" + apiErr.Error() + ")"
			}
			return apiErr.Error() + ". KairoX is temporarily unavailable (storage is down or overloaded); try again later."
		case http.StatusRequestEntityTooLarge:
			return apiErr.Error() + ". Narrow the time range, add tag filters or use an aggregator to return fewer points."
		}
	}
	return err.Error()
}

type kairoxClient struct {
	baseURL    *url.URL
	httpClient *http.Client
	settings   *models.PluginSettings
}

// newKairoxClient builds the HTTP client from Grafana's standard HTTP options
// (TLS fields, secure socks proxy for private data source connect, custom
// headers) and applies the plugin's own timeout. Authentication stays with the
// plugin (see buildRequest), so the SDK's basic auth is dropped to keep the
// two from conflicting.
func newKairoxClient(ctx context.Context, source backend.DataSourceInstanceSettings, settings *models.PluginSettings) (*kairoxClient, error) {
	if err := settings.Validate(); err != nil {
		return nil, err
	}

	baseURL, err := url.Parse(settings.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid KairoX URL: %w", err)
	}
	baseURL.Path = strings.TrimRight(baseURL.Path, "/")
	baseURL.RawPath = ""
	baseURL.RawQuery = ""
	baseURL.Fragment = ""

	opts, err := source.HTTPClientOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not read the HTTP settings of the data source: %w", err)
	}

	timeouts := httpclient.DefaultTimeoutOptions
	if opts.Timeouts != nil {
		timeouts = *opts.Timeouts
	}
	timeouts.Timeout = settings.Timeout()
	opts.Timeouts = &timeouts

	// The plugin sets Authorization itself from authType; Grafana's own basic
	// auth fields are not part of this data source's configuration.
	opts.BasicAuth = nil

	if settings.TLSSkipVerify {
		if opts.TLS == nil {
			opts.TLS = &httpclient.TLSOptions{}
		}
		opts.TLS.InsecureSkipVerify = true
	}

	httpClient, err := httpclient.New(opts)
	if err != nil {
		return nil, fmt.Errorf("could not create the HTTP client: %w", err)
	}

	return &kairoxClient{
		baseURL:    baseURL,
		httpClient: httpClient,
		settings:   settings,
	}, nil
}

func (c *kairoxClient) buildRequest(
	ctx context.Context,
	method string,
	endpoint string,
	params url.Values,
	body any,
) (*http.Request, error) {
	target := *c.baseURL
	target.Path = c.baseURL.Path + apiBasePath + endpoint
	if len(params) > 0 {
		target.RawQuery = params.Encode()
	}

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("could not encode the KairoX request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), payload)
	if err != nil {
		return nil, fmt.Errorf("could not create the KairoX request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	switch c.settings.AuthType {
	case models.AuthTypeAPIKey:
		req.Header.Set("Authorization", "Bearer "+c.settings.APIKey)
	case models.AuthTypeBasic:
		req.SetBasicAuth(c.settings.BasicUser, c.settings.BasicPassword)
	}

	return req, nil
}

func (c *kairoxClient) do(req *http.Request) ([]byte, error) {
	body, _, err := c.doWithHeader(req)
	return body, err
}

// doWithHeader is do that also returns the response headers.
func (c *kairoxClient) doWithHeader(req *http.Request) ([]byte, http.Header, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("request to KairoX at %s failed: %w", c.baseURL.String(), err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("could not read the KairoX response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, nil, fmt.Errorf("KairoX response is larger than %d MiB", maxResponseBytes>>20)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, nil, parseAPIError(resp.StatusCode, body)
	}

	return body, resp.Header, nil
}

func parseAPIError(status int, body []byte) *apiError {
	apiErr := &apiError{StatusCode: status}

	var parsed struct {
		Errors []string `json:"errors"`
		Error  string   `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		for _, message := range parsed.Errors {
			if message = strings.TrimSpace(message); message != "" {
				apiErr.Messages = append(apiErr.Messages, message)
			}
		}
		if len(apiErr.Messages) == 0 && parsed.Error != "" {
			apiErr.Messages = append(apiErr.Messages, parsed.Error)
		}
	}

	if len(apiErr.Messages) == 0 {
		if text := strings.TrimSpace(string(body)); text != "" {
			if len(text) > 300 {
				text = text[:300] + "..."
			}
			apiErr.Messages = []string{text}
		}
	}

	return apiErr
}

func (c *kairoxClient) get(ctx context.Context, endpoint string, params url.Values) ([]byte, error) {
	req, err := c.buildRequest(ctx, http.MethodGet, endpoint, params, nil)
	if err != nil {
		return nil, err
	}
	return c.do(req)
}

func (c *kairoxClient) post(ctx context.Context, endpoint string, body any) ([]byte, error) {
	req, err := c.buildRequest(ctx, http.MethodPost, endpoint, nil, body)
	if err != nil {
		return nil, err
	}
	return c.do(req)
}

// Health calls GET /api/v1/health/check, which answers 204 when healthy.
func (c *kairoxClient) Health(ctx context.Context) error {
	_, err := c.get(ctx, "/health/check", nil)
	return err
}

// Version calls GET /api/v1/version.
func (c *kairoxClient) Version(ctx context.Context) (string, error) {
	body, err := c.get(ctx, "/version", nil)
	if err != nil {
		return "", err
	}

	var out struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("could not decode the KairoX version response: %w", err)
	}
	return out.Version, nil
}

// MetricNames lists metric names, optionally only those starting with prefix.
func (c *kairoxClient) MetricNames(ctx context.Context, prefix string) ([]string, error) {
	var params url.Values
	if prefix != "" {
		params = url.Values{"prefix": {prefix}}
	}
	return c.list(ctx, "/metricnames", params)
}

// TagNames lists tag names.
func (c *kairoxClient) TagNames(ctx context.Context) ([]string, error) {
	return c.list(ctx, "/tagnames", nil)
}

// TagValues lists tag values.
func (c *kairoxClient) TagValues(ctx context.Context) ([]string, error) {
	return c.list(ctx, "/tagvalues", nil)
}

func (c *kairoxClient) list(ctx context.Context, endpoint string, params url.Values) ([]string, error) {
	body, err := c.get(ctx, endpoint, params)
	if err != nil {
		return nil, err
	}

	var out struct {
		Results []string `json:"results"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("could not decode the KairoX %s response: %w", strings.TrimPrefix(endpoint, "/"), err)
	}
	if out.Results == nil {
		out.Results = []string{}
	}
	return out.Results, nil
}

// Query runs POST /api/v1/datapoints/query. The x-kairox-partial header, when
// present, is returned in the Partial field of the response.
func (c *kairoxClient) Query(ctx context.Context, query kairoxQueryRequest) (*kairoxQueryResponse, error) {
	req, err := c.buildRequest(ctx, http.MethodPost, "/datapoints/query", nil, query)
	if err != nil {
		return nil, err
	}
	body, header, err := c.doWithHeader(req)
	if err != nil {
		return nil, err
	}

	var out kairoxQueryResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("could not decode the KairoX query response: %w", err)
	}
	out.Partial = strings.TrimSpace(header.Get(partialHeader))
	return &out, nil
}

// Tags runs POST /api/v1/datapoints/query/tags for one metric and returns its
// tag names with the sorted, de-duplicated values seen in [from, to].
func (c *kairoxClient) Tags(ctx context.Context, metric string, from, to int64) (map[string][]string, error) {
	body, err := c.post(ctx, "/datapoints/query/tags", kairoxQueryRequest{
		StartAbsolute: from,
		EndAbsolute:   to,
		Metrics:       []kairoxMetricQuery{{Name: metric}},
	})
	if err != nil {
		return nil, err
	}

	var out struct {
		Queries []struct {
			Results []struct {
				Tags map[string][]string `json:"tags"`
			} `json:"results"`
		} `json:"queries"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("could not decode the KairoX tags response: %w", err)
	}

	sets := map[string]map[string]struct{}{}
	for _, answer := range out.Queries {
		for _, result := range answer.Results {
			for name, values := range result.Tags {
				if sets[name] == nil {
					sets[name] = map[string]struct{}{}
				}
				for _, value := range values {
					sets[name][value] = struct{}{}
				}
			}
		}
	}

	tags := make(map[string][]string, len(sets))
	for name, set := range sets {
		values := make([]string, 0, len(set))
		for value := range set {
			values = append(values, value)
		}
		sort.Strings(values)
		tags[name] = values
	}
	return tags, nil
}
