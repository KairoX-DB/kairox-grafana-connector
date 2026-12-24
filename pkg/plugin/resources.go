package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// Resource paths served by CallResource and consumed by the query editor
// through DataSourceWithBackend.getResource().
const (
	resourceMetrics  = "/metrics"
	resourceTagNames = "/tagnames"
	resourceTagValue = "/tagvalues"
	resourceTags     = "/tags"

	defaultTagsRange = 24 * time.Hour
)

type listResponse struct {
	Results []string `json:"results"`
}

type tagsResponse struct {
	Tags map[string][]string `json:"tags"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// CallResource serves the metadata lookups used by the query editor. All
// KairoX calls, including authentication, happen here in the backend so that
// credentials never reach the browser.
func (d *Datasource) CallResource(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	if req.Method != "" && req.Method != http.MethodGet && req.Method != http.MethodHead {
		return sendJSON(sender, http.StatusMethodNotAllowed, errorResponse{Error: "only GET is supported for this resource"})
	}

	if d.configErr != nil {
		return sendJSON(sender, http.StatusBadRequest, errorResponse{Error: friendlyError(d.configErr)})
	}

	path, query := resourcePathAndQuery(req)

	if path == resourceTags {
		return d.callTags(ctx, query, sender)
	}

	var (
		results []string
		err     error
	)

	switch path {
	case resourceMetrics:
		results, err = d.client.MetricNames(ctx, strings.TrimSpace(query.Get("prefix")))
	case resourceTagNames:
		results, err = d.client.TagNames(ctx)
	case resourceTagValue:
		results, err = d.client.TagValues(ctx)
	default:
		return sendJSON(sender, http.StatusNotFound, errorResponse{Error: fmt.Sprintf("unknown resource path %q", path)})
	}

	if err != nil {
		return sendJSON(sender, int(statusForError(err)), errorResponse{Error: friendlyError(err)})
	}
	if results == nil {
		results = []string{}
	}

	return sendJSON(sender, http.StatusOK, listResponse{Results: results})
}

// resourcePathAndQuery normalises the forwarded path and collects the query
// string, which Grafana may pass either on req.Path or on req.URL.
func resourcePathAndQuery(req *backend.CallResourceRequest) (string, url.Values) {
	rawPath := req.Path
	rawQuery := ""

	if i := strings.IndexByte(rawPath, '?'); i >= 0 {
		rawPath, rawQuery = rawPath[:i], rawPath[i+1:]
	}
	if rawQuery == "" && req.URL != "" {
		if parsed, err := url.Parse(req.URL); err == nil {
			rawQuery = parsed.RawQuery
		}
	}

	query, _ := url.ParseQuery(rawQuery)
	return "/" + strings.Trim(rawPath, "/"), query
}

func sendJSON(sender backend.CallResourceResponseSender, status int, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":"could not encode the plugin response"}`)
	}

	return sender.Send(&backend.CallResourceResponse{
		Status: status,
		Headers: map[string][]string{
			"Content-Type": {"application/json"},
		},
		Body: body,
	})
}

// callTags serves GET tags?metric=<name>&from=<ms>&to=<ms>: the tag names and
// values of one metric over the range (default: the last 24 hours).
func (d *Datasource) callTags(ctx context.Context, query url.Values, sender backend.CallResourceResponseSender) error {
	metric := strings.TrimSpace(query.Get("metric"))
	if metric == "" {
		return sendJSON(sender, http.StatusBadRequest, errorResponse{Error: "metric is required"})
	}

	from, to, err := tagsRange(query, time.Now())
	if err != nil {
		return sendJSON(sender, http.StatusBadRequest, errorResponse{Error: err.Error()})
	}

	tags, err := d.client.Tags(ctx, metric, from, to)
	if err != nil {
		return sendJSON(sender, int(statusForError(err)), errorResponse{Error: friendlyError(err)})
	}
	return sendJSON(sender, http.StatusOK, tagsResponse{Tags: tags})
}

// tagsRange reads from/to (epoch milliseconds) and applies the defaults.
func tagsRange(query url.Values, now time.Time) (from, to int64, err error) {
	parse := func(name string) (int64, bool, error) {
		raw := strings.TrimSpace(query.Get(name))
		if raw == "" {
			return 0, false, nil
		}
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 0 {
			return 0, false, fmt.Errorf("%s must be a time in epoch milliseconds, got %q", name, raw)
		}
		return value, true, nil
	}

	from, hasFrom, err := parse("from")
	if err != nil {
		return 0, 0, err
	}
	to, hasTo, err := parse("to")
	if err != nil {
		return 0, 0, err
	}

	if !hasTo {
		to = now.UnixMilli()
	}
	if !hasFrom {
		from = to - defaultTagsRange.Milliseconds()
	}
	if to < from {
		return 0, 0, errors.New("to must not be before from")
	}
	return from, to, nil
}
