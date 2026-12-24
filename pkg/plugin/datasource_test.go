package plugin

import (
	"context"
	"encoding/json"
	"io"
	stdlog "log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func newTestDatasource(t *testing.T, serverURL, jsonData string, secrets map[string]string) *Datasource {
	t.Helper()

	instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
		Type:                    "kairox-datasource",
		URL:                     serverURL,
		JSONData:                json.RawMessage(jsonData),
		DecryptedSecureJSONData: secrets,
	})
	if err != nil {
		t.Fatalf("NewDatasource returned an error: %v", err)
	}

	datasource, ok := instance.(*Datasource)
	if !ok {
		t.Fatalf("unexpected instance type %T", instance)
	}
	return datasource
}

func TestNewDatasourceKeepsSettingsErrorsForHealthAndQueries(t *testing.T) {
	instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{})
	if err != nil {
		t.Fatalf("NewDatasource should not fail on invalid settings: %v", err)
	}
	datasource := instance.(*Datasource)

	health, err := datasource.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if health.Status != backend.HealthStatusError || !strings.Contains(health.Message, "KairoX URL is required") {
		t.Fatalf("unexpected health result: %+v", health)
	}

	resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
		Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"cpu"}`)}},
	})
	if err != nil {
		t.Fatalf("QueryData error: %v", err)
	}
	result := resp.Responses["A"]
	if result.Error == nil || !strings.Contains(result.Error.Error(), "KairoX URL is required") {
		t.Fatalf("unexpected query result: %+v", result)
	}
	if result.Status != backend.StatusBadRequest {
		t.Errorf("status = %v, want bad request", result.Status)
	}
}

func TestQueryDataSendsKairoxRequestAndConvertsResponse(t *testing.T) {
	var gotAuth, gotPath, gotMethod, gotContentType string
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"queries": [{
				"sample_size": 2,
				"results": [{
					"name": "cpu.load",
					"group_by": [{"name": "tag", "tags": ["host"], "group": {"host": "web-1"}}],
					"tags": {"host": ["web-1", "web-2"], "dc": ["y"]},
					"values": [[2000, 2], [1000, 1]]
				}]
			}]
		}`)
	}))
	defer server.Close()

	datasource := newTestDatasource(t, server.URL+"/", `{"authType":"apiKey"}`, map[string]string{"apiKey": "kx_test_key"})

	from := time.UnixMilli(1000)
	to := time.UnixMilli(3000)
	resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
		Queries: []backend.DataQuery{{
			RefID:     "A",
			TimeRange: backend.TimeRange{From: from, To: to},
			JSON: json.RawMessage(`{
				"metric": "cpu.load",
				"tags": [{"key": "host", "values": "web-1"}],
				"aggregators": [{"name": "avg", "samplingValue": 1, "samplingUnit": "minutes", "alignStartTime": true}],
				"groupBy": ["host"],
				"alias": "CPU {{host}}",
				"order": "asc",
				"limit": 10
			}`),
		}},
	})
	if err != nil {
		t.Fatalf("QueryData error: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/api/v1/datapoints/query" {
		t.Errorf("upstream request = %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer kx_test_key" {
		t.Errorf("Authorization = %q, want Bearer API key", gotAuth)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q", gotContentType)
	}

	assertJSON(t, gotBody, `{
		"start_absolute": 1000,
		"end_absolute": 3000,
		"metrics": [{
			"name": "cpu.load",
			"tags": {"host": ["web-1"]},
			"group_by": [{"name": "tag", "tags": ["host"]}],
			"aggregators": [{"name": "avg", "sampling": {"value": 1, "unit": "minutes"}, "align_start_time": true}],
			"limit": 10,
			"order": "asc"
		}]
	}`)

	result := resp.Responses["A"]
	if result.Error != nil {
		t.Fatalf("query failed: %v", result.Error)
	}
	if result.Status != backend.StatusOK {
		t.Errorf("status = %v, want OK", result.Status)
	}
	if len(result.Frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(result.Frames))
	}

	frame := result.Frames[0]
	valueField := frame.Fields[1]
	if frame.Name != "CPU web-1" || valueField.Config.DisplayNameFromDS != "CPU web-1" {
		t.Errorf("frame name = %q, display = %q", frame.Name, valueField.Config.DisplayNameFromDS)
	}
	if valueField.Labels["host"] != "web-1" || valueField.Labels["dc"] != "y" {
		t.Errorf("labels = %v", valueField.Labels)
	}
	values := nullableValues(valueField)
	if len(values) != 2 || values[0] != 1.0 || values[1] != 2.0 {
		t.Errorf("values = %#v, want [1 2] in ascending time order", values)
	}
}

func TestQueryDataBasicAuthAndNoAuth(t *testing.T) {
	t.Run("basic auth", func(t *testing.T) {
		var user, pass string
		var ok bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, pass, ok = r.BasicAuth()
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"queries":[{"results":[{"name":"m","values":[[1000,1]]}]}]}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{"authType":"basic","basicUser":"grafana"}`, map[string]string{"basicAuthPassword": "s3cret"})
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		if resp.Responses["A"].Error != nil {
			t.Fatalf("query failed: %v", resp.Responses["A"].Error)
		}
		if !ok || user != "grafana" || pass != "s3cret" {
			t.Errorf("basic auth = %q/%q (ok=%v)", user, pass, ok)
		}
	})

	t.Run("no auth", func(t *testing.T) {
		var authHeader string
		var hadHeader bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader = r.Header.Get("Authorization")
			_, hadHeader = r.Header["Authorization"]
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"queries":[{"results":[{"name":"m","values":[[1000,1]]}]}]}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		_, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		if hadHeader || authHeader != "" {
			t.Errorf("expected no Authorization header, got %q", authHeader)
		}
	})
}

func TestQueryDataErrors(t *testing.T) {
	t.Run("invalid query payload", func(t *testing.T) {
		datasource := newTestDatasource(t, "http://127.0.0.1:1", `{}`, nil)
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric": 5}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		if result := resp.Responses["A"]; result.Error == nil || !strings.Contains(result.Error.Error(), "could not read the query") {
			t.Fatalf("unexpected result: %+v", result)
		}
	})

	t.Run("missing metric", func(t *testing.T) {
		datasource := newTestDatasource(t, "http://127.0.0.1:1", `{}`, nil)
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		result := resp.Responses["A"]
		if result.Error == nil || !strings.Contains(result.Error.Error(), "metric is required") || result.Status != backend.StatusBadRequest {
			t.Fatalf("unexpected result: %+v", result)
		}
	})

	t.Run("upstream unauthorized", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"errors":["Invalid API key"]}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{"authType":"apiKey"}`, map[string]string{"apiKey": "bad"})
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		result := resp.Responses["A"]
		if result.Error == nil {
			t.Fatal("expected an error")
		}
		if result.Status != backend.StatusUnauthorized {
			t.Errorf("status = %v, want unauthorized", result.Status)
		}
		message := result.Error.Error()
		for _, want := range []string{"KairoX returned HTTP 401: Invalid API key", "Check the authentication settings"} {
			if !strings.Contains(message, want) {
				t.Errorf("message %q does not contain %q", message, want)
			}
		}
	})

	t.Run("upstream forbidden", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"errors":["Permission denied"]}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		result := resp.Responses["A"]
		if result.Status != backend.StatusForbidden || result.Error == nil || !strings.Contains(result.Error.Error(), "read access") {
			t.Fatalf("unexpected result: %+v", result)
		}
	})

	t.Run("malformed upstream response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"queries": "nope"}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
			Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
		})
		if err != nil {
			t.Fatalf("QueryData error: %v", err)
		}
		result := resp.Responses["A"]
		if result.Status != backend.StatusBadGateway || result.Error == nil || !strings.Contains(result.Error.Error(), "could not decode the KairoX query response") {
			t.Fatalf("unexpected result: %+v", result)
		}
	})
}

func TestQueryDataTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		server.Close()
	}()

	datasource := newTestDatasource(t, server.URL, `{"timeoutSeconds": 1}`, nil)

	started := time.Now()
	resp, err := datasource.QueryData(context.Background(), &backend.QueryDataRequest{
		Queries: []backend.DataQuery{{RefID: "A", JSON: json.RawMessage(`{"metric":"m"}`)}},
	})
	if err != nil {
		t.Fatalf("QueryData error: %v", err)
	}

	result := resp.Responses["A"]
	if result.Error == nil {
		t.Fatal("expected a timeout error")
	}
	if result.Status != backend.StatusTimeout {
		t.Errorf("status = %v, want timeout", result.Status)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("query took %v, expected it to stop at about 1s", elapsed)
	}
}

func TestCheckHealth(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var paths []string
		var authHeaders []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.URL.Path)
			authHeaders = append(authHeaders, r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/health/check":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v1/version":
				_, _ = io.WriteString(w, `{"version":"KairoX 1.2.3"}`)
			case "/api/v1/metricnames":
				_, _ = io.WriteString(w, `{"results":["cpu","mem"]}`)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL+"//", `{"authType":"apiKey"}`, map[string]string{"apiKey": "kx_health"})
		health, err := datasource.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
		if err != nil {
			t.Fatalf("CheckHealth error: %v", err)
		}
		if health.Status != backend.HealthStatusOk {
			t.Fatalf("status = %v, message = %q", health.Status, health.Message)
		}
		if want := "Connected to KairoX 1.2.3. 2 metrics are accessible with these credentials."; health.Message != want {
			t.Errorf("message = %q, want %q", health.Message, want)
		}
		if got := strings.Join(paths, ","); got != "/api/v1/health/check,/api/v1/version,/api/v1/metricnames" {
			t.Errorf("called paths = %s", got)
		}
		for i, header := range authHeaders {
			if header != "Bearer kx_health" {
				t.Errorf("request %d Authorization = %q", i, header)
			}
		}
	})

	t.Run("unhealthy", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"errors":["storage unavailable"]}`)
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		health, err := datasource.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
		if err != nil {
			t.Fatalf("CheckHealth error: %v", err)
		}
		if health.Status != backend.HealthStatusError || !strings.Contains(health.Message, "KairoX health check failed: KairoX returned HTTP 503: storage unavailable") {
			t.Fatalf("unexpected health result: %+v", health)
		}
	})

	t.Run("metrics forbidden", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/health/check":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v1/version":
				_, _ = io.WriteString(w, `{"version":"1.2.3"}`)
			default:
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"errors":["Forbidden"]}`)
			}
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		health, err := datasource.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
		if err != nil {
			t.Fatalf("CheckHealth error: %v", err)
		}
		if health.Status != backend.HealthStatusError ||
			!strings.Contains(health.Message, "listing metrics failed: KairoX returned HTTP 403: Forbidden") ||
			!strings.Contains(health.Message, "read access") {
			t.Fatalf("unexpected health result: %+v", health)
		}
	})

	t.Run("empty version", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/health/check":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v1/version":
				_, _ = io.WriteString(w, `{"version":""}`)
			case "/api/v1/metricnames":
				_, _ = io.WriteString(w, `{"results":[]}`)
			}
		}))
		defer server.Close()

		datasource := newTestDatasource(t, server.URL, `{}`, nil)
		health, err := datasource.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
		if err != nil {
			t.Fatalf("CheckHealth error: %v", err)
		}
		if health.Status != backend.HealthStatusOk || health.Message != "Connected to KairoX. 0 metrics are accessible with these credentials." {
			t.Fatalf("unexpected health result: %+v", health)
		}
	})
}

func TestTLSSkipVerify(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/health/check":
			w.WriteHeader(http.StatusNoContent)
		case "/api/v1/version":
			_, _ = io.WriteString(w, `{"version":"2.0.0"}`)
		case "/api/v1/metricnames":
			_, _ = io.WriteString(w, `{"results":["cpu"]}`)
		}
	}))
	server.Config.ErrorLog = stdlog.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()

	strict := newTestDatasource(t, server.URL, `{}`, nil)
	health, err := strict.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if health.Status != backend.HealthStatusError || !strings.Contains(health.Message, "KairoX health check failed") {
		t.Fatalf("self-signed certificate should fail without tlsSkipVerify: %+v", health)
	}

	insecure := newTestDatasource(t, server.URL, `{"tlsSkipVerify":true}`, nil)
	health, err = insecure.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if health.Status != backend.HealthStatusOk {
		t.Fatalf("tlsSkipVerify should accept the self-signed certificate: %+v", health)
	}
}

type captureSender struct {
	responses []*backend.CallResourceResponse
}

func (s *captureSender) Send(resp *backend.CallResourceResponse) error {
	s.responses = append(s.responses, resp)
	return nil
}

func callResource(t *testing.T, datasource *Datasource, req *backend.CallResourceRequest) (int, map[string]any) {
	t.Helper()

	sender := &captureSender{}
	if err := datasource.CallResource(context.Background(), req, sender); err != nil {
		t.Fatalf("CallResource error: %v", err)
	}
	if len(sender.responses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sender.responses))
	}

	response := sender.responses[0]
	var body map[string]any
	if err := json.Unmarshal(response.Body, &body); err != nil {
		t.Fatalf("response body is not JSON: %s (%v)", response.Body, err)
	}
	if contentType := response.Headers["Content-Type"]; len(contentType) != 1 || contentType[0] != "application/json" {
		t.Errorf("Content-Type = %v", response.Headers["Content-Type"])
	}
	return response.Status, body
}

func TestCallResource(t *testing.T) {
	type upstreamCall struct {
		path string
		raw  string
	}
	var calls []upstreamCall

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, upstreamCall{path: r.URL.Path, raw: r.URL.RawQuery})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"results":["a","b"]}`)
	}))
	defer server.Close()

	datasource := newTestDatasource(t, server.URL, `{"authType":"apiKey"}`, map[string]string{"apiKey": "kx_meta"})

	cases := []struct {
		name     string
		path     string
		url      string
		wantPath string
		wantRaw  string
	}{
		{name: "metrics", path: "/metrics", wantPath: "/api/v1/metricnames"},
		{name: "metrics with prefix in URL", path: "/metrics", url: "http://grafana.local/api/datasources/uid/x/resources/metrics?prefix=cp", wantPath: "/api/v1/metricnames", wantRaw: "prefix=cp"},
		{name: "metrics with prefix in path", path: "/metrics?prefix=mem", wantPath: "/api/v1/metricnames", wantRaw: "prefix=mem"},
		{name: "metrics trailing slash", path: "/metrics/", wantPath: "/api/v1/metricnames"},
		{name: "tagnames", path: "/tagnames", wantPath: "/api/v1/tagnames"},
		{name: "tagvalues", path: "/tagvalues", wantPath: "/api/v1/tagvalues"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls = nil
			status, body := callResource(t, datasource, &backend.CallResourceRequest{Method: http.MethodGet, Path: tc.path, URL: tc.url})
			if status != http.StatusOK {
				t.Fatalf("status = %d, body = %v", status, body)
			}
			results, ok := body["results"].([]any)
			if !ok || len(results) != 2 || results[0] != "a" || results[1] != "b" {
				t.Fatalf("body = %v", body)
			}
			if len(calls) != 1 || calls[0].path != tc.wantPath || calls[0].raw != tc.wantRaw {
				t.Fatalf("upstream calls = %+v, want path %q query %q", calls, tc.wantPath, tc.wantRaw)
			}
		})
	}
}

func TestCallResourceErrors(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/api/v1/metricnames":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"errors":["Invalid API key"]}`)
		case "/api/v1/tagnames":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "<html>bad gateway</html>")
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"results":[]}`)
		}
	}))
	defer server.Close()

	datasource := newTestDatasource(t, server.URL, `{}`, nil)

	t.Run("upstream unauthorized", func(t *testing.T) {
		status, body := callResource(t, datasource, &backend.CallResourceRequest{Method: http.MethodGet, Path: "/metrics"})
		message, _ := body["error"].(string)
		if status != http.StatusUnauthorized || !strings.Contains(message, "Invalid API key") || !strings.Contains(message, "Check the authentication settings") {
			t.Fatalf("status = %d, body = %v", status, body)
		}
	})

	t.Run("upstream text error", func(t *testing.T) {
		status, body := callResource(t, datasource, &backend.CallResourceRequest{Method: http.MethodGet, Path: "/tagnames"})
		message, _ := body["error"].(string)
		if status != http.StatusBadGateway || !strings.Contains(message, "KairoX returned HTTP 502: <html>bad gateway</html>") {
			t.Fatalf("status = %d, body = %v", status, body)
		}
	})

	t.Run("unknown path", func(t *testing.T) {
		before := calls
		status, body := callResource(t, datasource, &backend.CallResourceRequest{Method: http.MethodGet, Path: "/nope"})
		message, _ := body["error"].(string)
		if status != http.StatusNotFound || !strings.Contains(message, "unknown resource path") {
			t.Fatalf("status = %d, body = %v", status, body)
		}
		if calls != before {
			t.Errorf("unknown resource path must not call KairoX")
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		before := calls
		status, body := callResource(t, datasource, &backend.CallResourceRequest{Method: http.MethodPost, Path: "/metrics"})
		message, _ := body["error"].(string)
		if status != http.StatusMethodNotAllowed || !strings.Contains(message, "only GET is supported") {
			t.Fatalf("status = %d, body = %v", status, body)
		}
		if calls != before {
			t.Errorf("POST must not call KairoX")
		}
	})

	t.Run("configuration error", func(t *testing.T) {
		invalid := newTestDatasource(t, "http://127.0.0.1:1", `{"authType":"apiKey"}`, nil)
		status, body := callResource(t, invalid, &backend.CallResourceRequest{Method: http.MethodGet, Path: "/metrics"})
		message, _ := body["error"].(string)
		if status != http.StatusBadRequest || !strings.Contains(message, "API key is required") {
			t.Fatalf("status = %d, body = %v", status, body)
		}
	})

	t.Run("empty results encode as an array", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
		}))
		defer server.Close()

		empty := newTestDatasource(t, server.URL, `{}`, nil)
		status, body := callResource(t, empty, &backend.CallResourceRequest{Method: http.MethodGet, Path: "/metrics"})
		results, ok := body["results"].([]any)
		if status != http.StatusOK || !ok || len(results) != 0 {
			t.Fatalf("status = %d, body = %v", status, body)
		}
	})
}
