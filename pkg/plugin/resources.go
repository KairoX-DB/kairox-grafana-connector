package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// Resource paths served by CallResource and consumed by the query editor
// through DataSourceWithBackend.getResource().
const (
	resourceMetrics  = "/metrics"
	resourceTagNames = "/tagnames"
	resourceTagValue = "/tagvalues"
)

type listResponse struct {
	Results []string `json:"results"`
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
