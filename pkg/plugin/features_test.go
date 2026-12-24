package plugin

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KairoX-DB/kairox-grafana-connector/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const okQueryResponse = `{"queries":[{"results":[{"name":"m","tags":{"host":["a"]},"values":[[1000,1],[2000,2]]}]}]}`

// runQuery sends one query through QueryData and returns its response.
func runQuery(t *testing.T, ds *Datasource, q backend.DataQuery) backend.DataResponse {
	t.Helper()
	if q.RefID == "" {
		q.RefID = "A"
	}
	resp, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{q}})
	if err != nil {
		t.Fatalf("QueryData error: %v", err)
	}
	return resp.Responses[q.RefID]
}

func timeRange(fromMs, toMs int64) backend.TimeRange {
	return backend.TimeRange{From: time.UnixMilli(fromMs), To: time.UnixMilli(toMs)}
}

// captureServer answers every request with body (and optional headers) and
// records the last request body.
func captureServer(t *testing.T, body string, header map[string]string, status int) (*httptest.Server, func() map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var last map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		last = nil
		_ = json.Unmarshal(raw, &last)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		for k, v := range header {
			w.Header().Set(k, v)
		}
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server, func() map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return last
	}
}

func TestPartialResultsAddWarningNotice(t *testing.T) {
	server, _ := captureServer(t, okQueryResponse, map[string]string{"x-kairox-partial": "storage-unavailable"}, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m"}`)})
	if result.Error != nil || len(result.Frames) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	notices := result.Frames[0].Meta.Notices
	if len(notices) != 1 || notices[0].Severity != data.NoticeSeverityWarning {
		t.Fatalf("notices = %+v", notices)
	}
	want := "KairoX returned partial data (storage-unavailable): storage was unavailable, so only recently written points are shown."
	if notices[0].Text != want {
		t.Errorf("notice text = %q", notices[0].Text)
	}
}

func TestPartialResultsWithoutFramesReturnEmptyFrameWithNotice(t *testing.T) {
	server, _ := captureServer(t, `{"queries":[{"results":[{"name":"m","values":[]}]}]}`, map[string]string{"X-Kairox-Partial": "storage-unavailable"}, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m"}`)})
	if len(result.Frames) != 1 || len(result.Frames[0].Fields) != 0 {
		t.Fatalf("expected one empty frame, got %+v", result.Frames)
	}
	if n := result.Frames[0].Meta.Notices; len(n) != 1 || n[0].Severity != data.NoticeSeverityWarning {
		t.Fatalf("notices = %+v", n)
	}
}

func TestCompleteResultsHaveNoNoticeAndMultiFrameType(t *testing.T) {
	server, _ := captureServer(t, okQueryResponse, nil, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m"}`)})
	if len(result.Frames) != 1 {
		t.Fatalf("frames = %d", len(result.Frames))
	}
	meta := result.Frames[0].Meta
	if meta == nil || meta.Type != data.FrameTypeTimeSeriesMulti || meta.TypeVersion != (data.FrameTypeVersion{0, 1}) {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.Notices) != 0 {
		t.Errorf("unexpected notices: %+v", meta.Notices)
	}
}

func TestTimeZone(t *testing.T) {
	server, last := captureServer(t, okQueryResponse, nil, 0)

	t.Run("query zone wins over default", func(t *testing.T) {
		ds := newTestDatasource(t, server.URL, `{"defaultTimeZone":"UTC"}`, nil)
		result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m","timeZone":"Asia/Kolkata"}`)})
		if result.Error != nil {
			t.Fatal(result.Error)
		}
		if got := last()["time_zone"]; got != "Asia/Kolkata" {
			t.Errorf("time_zone = %v", got)
		}
	})

	t.Run("default zone used when query has none", func(t *testing.T) {
		ds := newTestDatasource(t, server.URL, `{"defaultTimeZone":"Europe/Berlin"}`, nil)
		runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m"}`)})
		if got := last()["time_zone"]; got != "Europe/Berlin" {
			t.Errorf("time_zone = %v", got)
		}
	})

	t.Run("omitted when neither is set", func(t *testing.T) {
		ds := newTestDatasource(t, server.URL, `{}`, nil)
		runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m"}`)})
		if _, present := last()["time_zone"]; present {
			t.Errorf("time_zone should be omitted: %v", last())
		}
	})

	t.Run("invalid query zone is a bad request", func(t *testing.T) {
		ds := newTestDatasource(t, server.URL, `{}`, nil)
		result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(`{"metric":"m","timeZone":"Mars/Base"}`)})
		if result.Status != backend.StatusBadRequest || result.Error == nil || !strings.Contains(result.Error.Error(), `unknown time zone "Mars/Base"`) {
			t.Fatalf("unexpected result: %+v", result)
		}
	})

	t.Run("invalid default zone is a settings error", func(t *testing.T) {
		ds := newTestDatasource(t, server.URL, `{"defaultTimeZone":"Nope/Zone"}`, nil)
		health, _ := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
		if health.Status != backend.HealthStatusError || !strings.Contains(health.Message, "default time zone") {
			t.Fatalf("health = %+v", health)
		}
	})

	t.Run("Local is rejected", func(t *testing.T) {
		if err := models.ValidateTimeZone("Local"); err == nil {
			t.Fatal("expected an error for Local")
		}
	})
}

func TestAlignmentFlags(t *testing.T) {
	from, to := time.UnixMilli(0), time.UnixMilli(1000)
	build := func(a aggregatorModel) (kairoxQueryRequest, error) {
		return buildKairoxQuery(queryModel{Metric: "m", Aggregators: []aggregatorModel{a}}, from, to)
	}

	got, err := build(aggregatorModel{Name: "avg", SamplingValue: floatPtr(1), SamplingUnit: "minutes", AlignSampling: true, AlignEndTime: true})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, got.Metrics[0].Aggregators, `[{"name":"avg","sampling":{"value":1,"unit":"minutes"},"align_sampling":true,"align_end_time":true}]`)

	got, err = build(aggregatorModel{Name: "max", SamplingValue: floatPtr(2), SamplingUnit: "hours", AlignSampling: true, AlignStartTime: true})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, got.Metrics[0].Aggregators, `[{"name":"max","sampling":{"value":2,"unit":"hours"},"align_sampling":true,"align_start_time":true}]`)

	if _, err = build(aggregatorModel{Name: "avg", AlignStartTime: true, AlignEndTime: true}); err == nil || !strings.Contains(err.Error(), "cannot be used together") {
		t.Fatalf("start+end should be rejected, got %v", err)
	}

	// Non-range aggregators do not take the flags; they are ignored.
	got, err = build(aggregatorModel{Name: "gaps", AlignSampling: true, AlignStartTime: true, AlignEndTime: true})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, got.Metrics[0].Aggregators, `[{"name":"gaps","sampling":{"value":1,"unit":"minutes"}}]`)
}

func TestAutoSample(t *testing.T) {
	const hour = int64(3600_000)
	cases := []struct {
		name     string
		model    string
		interval time.Duration
		maxPts   int64
		from, to int64
		want     string // expected aggregators JSON, "" for none
		wantErr  string
	}{
		{name: "off by default", model: `{"metric":"m"}`, interval: time.Minute, maxPts: 100, to: hour},
		{
			name: "interval wins", model: `{"metric":"m","autoSample":true}`, interval: 30 * time.Second, maxPts: 1000, to: hour,
			want: `[{"name":"avg","sampling":{"value":30,"unit":"seconds"},"align_sampling":true}]`,
		},
		{
			name: "range/maxDataPoints wins, ceil to ms", model: `{"metric":"m","autoSample":true,"autoSampleAggregator":"MAX"}`, interval: time.Second, maxPts: 2, to: 4000,
			want: `[{"name":"max","sampling":{"value":2,"unit":"seconds"},"align_sampling":true}]`,
		},
		{
			name: "not exact seconds stays milliseconds", model: `{"metric":"m","autoSample":true}`, interval: time.Millisecond, maxPts: 3, to: 1000,
			want: `[{"name":"avg","sampling":{"value":334,"unit":"milliseconds"},"align_sampling":true}]`,
		},
		{
			name: "hours", model: `{"metric":"m","autoSample":true,"autoSampleAggregator":"sum"}`, interval: 2 * time.Hour, maxPts: 10, to: hour,
			want: `[{"name":"sum","sampling":{"value":2,"unit":"hours"},"align_sampling":true}]`,
		},
		{
			name: "days", model: `{"metric":"m","autoSample":true}`, interval: 48 * time.Hour, to: hour,
			want: `[{"name":"avg","sampling":{"value":2,"unit":"days"},"align_sampling":true}]`,
		},
		{
			name: "at least 1ms", model: `{"metric":"m","autoSample":true}`, to: hour,
			want: `[{"name":"avg","sampling":{"value":1,"unit":"milliseconds"},"align_sampling":true}]`,
		},
		{
			name: "prepended before other aggregators", model: `{"metric":"m","autoSample":true,"aggregators":[{"name":"rate"}]}`, interval: time.Minute, to: hour,
			want: `[{"name":"avg","sampling":{"value":1,"unit":"minutes"},"align_sampling":true},{"name":"rate","unit":"seconds"}]`,
		},
		{
			name: "skipped when a sampling aggregator exists", model: `{"metric":"m","autoSample":true,"aggregators":[{"name":"max","samplingValue":5,"samplingUnit":"minutes"}]}`, interval: time.Minute, to: hour,
			want: `[{"name":"max","sampling":{"value":5,"unit":"minutes"}}]`,
		},
		{name: "bad aggregator", model: `{"metric":"m","autoSample":true,"autoSampleAggregator":"dev"}`, interval: time.Minute, to: hour, wantErr: "auto-sample aggregator must be one of"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var qm queryModel
			if err := json.Unmarshal([]byte(tc.model), &qm); err != nil {
				t.Fatal(err)
			}
			got, err := buildKairoxQueryWithContext(qm, time.UnixMilli(tc.from), time.UnixMilli(tc.to), queryContext{Interval: tc.interval, MaxDataPoints: tc.maxPts})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(got.Metrics[0].Aggregators) != 0 {
					t.Fatalf("unexpected aggregators: %v", got.Metrics[0].Aggregators)
				}
				return
			}
			assertJSON(t, got.Metrics[0].Aggregators, tc.want)
		})
	}
}

func TestAutoSampleUsesDataQueryIntervalEndToEnd(t *testing.T) {
	server, last := captureServer(t, okQueryResponse, nil, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	runQuery(t, ds, backend.DataQuery{
		TimeRange:     timeRange(0, 600_000),
		Interval:      15 * time.Second,
		MaxDataPoints: 1000,
		JSON:          json.RawMessage(`{"metric":"m","autoSample":true}`),
	})
	assertJSON(t, last()["metrics"], `[{"name":"m","aggregators":[{"name":"avg","sampling":{"value":15,"unit":"seconds"},"align_sampling":true}]}]`)
}

func TestLimitValidation(t *testing.T) {
	const want = "limit must be a whole number of 0 or more"
	for _, limit := range []string{`10.5`, `-1`, `"10"`, `true`, `1e400`} {
		t.Run(limit, func(t *testing.T) {
			_, err := decodeQueryModel(json.RawMessage(`{"metric":"m","limit":` + limit + `}`))
			if err == nil || err.Error() != want {
				t.Fatalf("limit %s: got %v, want %q", limit, err, want)
			}
		})
	}

	for limit, wantLimit := range map[string]*int{`0`: intPtr(0), `100`: intPtr(100), `1e2`: intPtr(100), `10.0`: intPtr(10), `null`: nil} {
		qm, err := decodeQueryModel(json.RawMessage(`{"metric":"m","limit":` + limit + `}`))
		if err != nil {
			t.Fatalf("limit %s: %v", limit, err)
		}
		if (qm.Limit == nil) != (wantLimit == nil) || (qm.Limit != nil && *qm.Limit != *wantLimit) {
			t.Errorf("limit %s decoded as %v", limit, qm.Limit)
		}
	}

	// Through QueryData: a friendly bad request, not a Go unmarshal error.
	ds := newTestDatasource(t, "http://127.0.0.1:1", `{}`, nil)
	result := runQuery(t, ds, backend.DataQuery{JSON: json.RawMessage(`{"metric":"m","limit":10.5}`)})
	if result.Status != backend.StatusBadRequest || result.Error == nil || result.Error.Error() != want {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantStatus backend.Status
		wantText   []string
	}{
		{
			name: "cancelled", status: 409, body: `{"errors":["query cancelled"]}`,
			wantStatus: backend.Status(409), wantText: []string{"cancelled on the KairoX server", "query cancelled"},
		},
		{
			name: "slot timeout", status: 503, body: `{"errors":["too many queries are running; retry shortly"]}`,
			wantStatus: backend.StatusTooManyRequests, wantText: []string{"KairoX is busy: all query slots are in use, try again"},
		},
		{
			name: "storage down", status: 503, body: `{"errors":["storage unavailable"]}`,
			wantStatus: backend.Status(503), wantText: []string{"storage unavailable", "storage is down or overloaded"},
		},
		{
			name: "too many points", status: 413, body: `{"errors":["the query reads more than 10 points"]}`,
			wantStatus: backend.StatusBadRequest, wantText: []string{"reads more than 10 points", "Narrow the time range"},
		},
		{
			name: "unauthorized keeps hint", status: 401, body: `{"errors":["nope"]}`,
			wantStatus: backend.StatusUnauthorized, wantText: []string{"Check the authentication settings"},
		},
		{
			name: "forbidden keeps hint", status: 403, body: `{"errors":["nope"]}`,
			wantStatus: backend.StatusForbidden, wantText: []string{"read access"},
		},
		{
			name: "gateway timeout", status: 504, body: `{"errors":["the query ran longer"]}`,
			wantStatus: backend.StatusTimeout, wantText: []string{"the query ran longer"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, _ := captureServer(t, tc.body, nil, tc.status)
			ds := newTestDatasource(t, server.URL, `{}`, nil)
			result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 1000), JSON: json.RawMessage(`{"metric":"m"}`)})
			if result.Status != tc.wantStatus || result.Error == nil {
				t.Fatalf("status = %v, error = %v; want %v", result.Status, result.Error, tc.wantStatus)
			}
			for _, text := range tc.wantText {
				if !strings.Contains(result.Error.Error(), text) {
					t.Errorf("message %q does not contain %q", result.Error.Error(), text)
				}
			}
		})
	}
}

func TestTagsResource(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		gotBody = nil
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"queries":[{"results":[{"name":"cpu","tags":{"host":["b","a","b"],"dc":["y"]},"values":[]}]}]}`)
	}))
	defer server.Close()
	ds := newTestDatasource(t, server.URL, `{"authType":"apiKey"}`, map[string]string{"apiKey": "k"})

	status, body := callResource(t, ds, &backend.CallResourceRequest{Method: "GET", Path: "tags", URL: "tags?metric=cpu&from=1000&to=2000"})
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %v", status, body)
	}
	assertJSON(t, body, `{"tags":{"host":["a","b"],"dc":["y"]}}`)
	if gotPath != "/api/v1/datapoints/query/tags" || gotAuth != "Bearer k" {
		t.Errorf("upstream path = %q, auth = %q", gotPath, gotAuth)
	}
	assertJSON(t, gotBody, `{"start_absolute":1000,"end_absolute":2000,"metrics":[{"name":"cpu"}]}`)

	t.Run("default range is the last 24h", func(t *testing.T) {
		before := time.Now().UnixMilli()
		status, _ := callResource(t, ds, &backend.CallResourceRequest{Method: "GET", Path: "/tags?metric=cpu"})
		if status != http.StatusOK {
			t.Fatalf("status = %d", status)
		}
		end := int64(gotBody["end_absolute"].(float64))
		start := int64(gotBody["start_absolute"].(float64))
		if end < before || end-start != 24*3600*1000 {
			t.Errorf("range = [%d, %d]", start, end)
		}
	})

	t.Run("validation", func(t *testing.T) {
		for _, tc := range []struct{ name, path, want string }{
			{"missing metric", "/tags", "metric is required"},
			{"bad from", "/tags?metric=cpu&from=abc", "from must be"},
			{"negative to", "/tags?metric=cpu&to=-5", "to must be"},
			{"reversed", "/tags?metric=cpu&from=5&to=1", "to must not be before from"},
		} {
			status, body := callResource(t, ds, &backend.CallResourceRequest{Method: "GET", Path: tc.path})
			if status != http.StatusBadRequest || !strings.Contains(fmt.Sprint(body["error"]), tc.want) {
				t.Errorf("%s: status = %d, body = %v", tc.name, status, body)
			}
		}
	})

	t.Run("upstream error", func(t *testing.T) {
		failing, _ := captureServer(t, `{"errors":["denied"]}`, nil, 403)
		ds := newTestDatasource(t, failing.URL, `{}`, nil)
		status, body := callResource(t, ds, &backend.CallResourceRequest{Method: "GET", Path: "/tags?metric=cpu"})
		if status != http.StatusForbidden || !strings.Contains(fmt.Sprint(body["error"]), "read access") {
			t.Errorf("status = %d, body = %v", status, body)
		}
	})
}

func TestQueriesRunConcurrentlyWithBoundAndKeyedByRefID(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Metrics []struct {
				Name string `json:"name"`
			} `json:"metrics"`
		}
		_ = json.Unmarshal(raw, &body)

		current := inFlight.Add(1)
		for {
			seen := maxInFlight.Load()
			if current <= seen || maxInFlight.CompareAndSwap(seen, current) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		inFlight.Add(-1)

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"queries":[{"results":[{"name":%q,"values":[[1000,1]]}]}]}`, body.Metrics[0].Name)
	}))
	defer server.Close()
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	req := &backend.QueryDataRequest{}
	for i := 0; i < 8; i++ {
		req.Queries = append(req.Queries, backend.DataQuery{
			RefID:     fmt.Sprintf("Q%d", i),
			TimeRange: timeRange(0, 1000),
			JSON:      json.RawMessage(fmt.Sprintf(`{"metric":"metric%d"}`, i)),
		})
	}

	start := time.Now()
	resp, err := ds.QueryData(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)

	for i := 0; i < 8; i++ {
		result, ok := resp.Responses[fmt.Sprintf("Q%d", i)]
		if !ok || result.Error != nil || len(result.Frames) != 1 || result.Frames[0].Name != fmt.Sprintf("metric%d", i) {
			t.Fatalf("response Q%d = %+v", i, result)
		}
	}
	if max := maxInFlight.Load(); max < 2 || max > maxConcurrentQueries {
		t.Errorf("max concurrent upstream requests = %d, want between 2 and %d", max, maxConcurrentQueries)
	}
	if elapsed >= 700*time.Millisecond {
		t.Errorf("8 x 100ms queries took %v: they look sequential", elapsed)
	}
}

func TestClientConfigWithGrafanaHTTPSettings(t *testing.T) {
	newServer := func(t *testing.T) (*httptest.Server, *string, *string) {
		var user, auth string
		var mu sync.Mutex
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, _, _ := r.BasicAuth()
			mu.Lock()
			user, auth = u, r.Header.Get("Authorization")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, okQueryResponse)
		}))
		t.Cleanup(server.Close)
		return server, &user, &auth
	}
	query := backend.DataQuery{TimeRange: timeRange(0, 1000), JSON: json.RawMessage(`{"metric":"m"}`)}

	t.Run("custom CA certificate and server name", func(t *testing.T) {
		server, _, _ := newServer(t)
		caPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))

		instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
			Type:                    "kairox-datasource",
			URL:                     server.URL,
			JSONData:                json.RawMessage(`{"tlsAuthWithCACert":true,"serverName":"example.com"}`),
			DecryptedSecureJSONData: map[string]string{"tlsCACert": caPEM},
		})
		if err != nil {
			t.Fatal(err)
		}
		// The httptest certificate is valid for example.com, not 127.0.0.1,
		// so this only passes if serverName and the CA are honoured.
		result := runQuery(t, instance.(*Datasource), query)
		if result.Error != nil {
			t.Fatalf("query with CA cert failed: %v", result.Error)
		}

		// Without the CA the same server is rejected.
		strict := newTestDatasource(t, server.URL, `{}`, nil)
		if result := runQuery(t, strict, query); result.Error == nil {
			t.Fatal("untrusted certificate should be rejected")
		}
	})

	t.Run("tlsSkipVerify keeps working", func(t *testing.T) {
		server, _, _ := newServer(t)
		ds := newTestDatasource(t, server.URL, `{"tlsSkipVerify":true}`, nil)
		if result := runQuery(t, ds, query); result.Error != nil {
			t.Fatalf("query failed: %v", result.Error)
		}
	})

	t.Run("grafana basic auth fields do not override the plugin's auth", func(t *testing.T) {
		server, user, auth := newServer(t)
		instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
			Type:                    "kairox-datasource",
			URL:                     server.URL,
			BasicAuthEnabled:        true,
			BasicAuthUser:           "grafana-user",
			User:                    "legacy-user",
			JSONData:                json.RawMessage(`{"tlsSkipVerify":true,"authType":"apiKey","basicAuth":true,"basicAuthUser":"x"}`),
			DecryptedSecureJSONData: map[string]string{"apiKey": "kx_key", "basicAuthPassword": "pw"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result := runQuery(t, instance.(*Datasource), query); result.Error != nil {
			t.Fatalf("query failed: %v", result.Error)
		}
		if *auth != "Bearer kx_key" || *user != "" {
			t.Errorf("Authorization = %q (basic user %q), want only the plugin's Bearer key", *auth, *user)
		}
	})

	t.Run("plugin basic auth uses the plugin's credentials", func(t *testing.T) {
		server, user, _ := newServer(t)
		ds := newTestDatasource(t, server.URL, `{"tlsSkipVerify":true,"authType":"basic","basicUser":"me"}`, map[string]string{"basicAuthPassword": "kx_key"})
		if result := runQuery(t, ds, query); result.Error != nil {
			t.Fatalf("query failed: %v", result.Error)
		}
		if *user != "me" {
			t.Errorf("basic user = %q", *user)
		}
	})

	t.Run("plugin timeout still applies", func(t *testing.T) {
		release := make(chan struct{})
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		defer slow.Close()
		defer close(release)

		ds := newTestDatasource(t, slow.URL, `{"timeoutSeconds":1,"timeout":120}`, nil)
		start := time.Now()
		result := runQuery(t, ds, query)
		if result.Error == nil || time.Since(start) > 10*time.Second {
			t.Fatalf("expected a timeout error within the plugin's timeout, got %+v after %v", result.Error, time.Since(start))
		}
	})
}

// socks5Stub is a minimal unauthenticated SOCKS5 server that tunnels to the
// requested address and records it.
func socks5Stub(t *testing.T) (addr string, targets func() []string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	var mu sync.Mutex
	var seen []string
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(client net.Conn) {
				defer func() { _ = client.Close() }()
				head := make([]byte, 2)
				if _, err := io.ReadFull(client, head); err != nil {
					return
				}
				if _, err := io.ReadFull(client, make([]byte, head[1])); err != nil { // methods
					return
				}
				_, _ = client.Write([]byte{5, 0}) // no authentication

				req := make([]byte, 4)
				if _, err := io.ReadFull(client, req); err != nil {
					return
				}
				var host string
				switch req[3] {
				case 1:
					ip := make([]byte, 4)
					_, _ = io.ReadFull(client, ip)
					host = net.IP(ip).String()
				case 3:
					l := make([]byte, 1)
					_, _ = io.ReadFull(client, l)
					name := make([]byte, l[0])
					_, _ = io.ReadFull(client, name)
					host = string(name)
				default:
					return
				}
				portBytes := make([]byte, 2)
				_, _ = io.ReadFull(client, portBytes)
				target := net.JoinHostPort(host, fmt.Sprint(int(portBytes[0])<<8|int(portBytes[1])))

				mu.Lock()
				seen = append(seen, target)
				mu.Unlock()

				upstream, err := net.Dial("tcp", target)
				if err != nil {
					_, _ = client.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
					return
				}
				defer func() { _ = upstream.Close() }()
				_, _ = client.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(upstream, client); done <- struct{}{} }()
				go func() { _, _ = io.Copy(client, upstream); done <- struct{}{} }()
				<-done
			}(conn)
		}
	}()

	return listener.Addr().String(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func TestSecureSocksProxy(t *testing.T) {
	server, _ := captureServer(t, okQueryResponse, nil, 0)
	proxyAddr, targets := socks5Stub(t)

	ctx := backend.WithGrafanaConfig(context.Background(), backend.NewGrafanaCfg(map[string]string{
		proxy.PluginSecureSocksProxyEnabled:       "true",
		proxy.PluginSecureSocksProxyProxyAddress:  proxyAddr,
		proxy.PluginSecureSocksProxyAllowInsecure: "true",
	}))

	newSettings := func(jsonData string) backend.DataSourceInstanceSettings {
		return backend.DataSourceInstanceSettings{Type: "kairox-datasource", Name: "kx", URL: server.URL, JSONData: json.RawMessage(jsonData)}
	}
	query := backend.DataQuery{RefID: "A", TimeRange: timeRange(0, 1000), JSON: json.RawMessage(`{"metric":"m"}`)}

	t.Run("enabled on the data source routes through the proxy", func(t *testing.T) {
		instance, err := NewDatasource(ctx, newSettings(`{"enableSecureSocksProxy":true}`))
		if err != nil {
			t.Fatal(err)
		}
		ds := instance.(*Datasource)
		if ds.configErr != nil {
			t.Fatalf("configErr: %v", ds.configErr)
		}
		resp, err := ds.QueryData(ctx, &backend.QueryDataRequest{Queries: []backend.DataQuery{query}})
		if err != nil {
			t.Fatal(err)
		}
		if result := resp.Responses["A"]; result.Error != nil {
			t.Fatalf("query failed: %v", result.Error)
		}
		if got := targets(); len(got) == 0 || got[0] != strings.TrimPrefix(server.URL, "http://") {
			t.Errorf("proxy targets = %v, want the KairoX server", got)
		}
	})

	t.Run("disabled on the data source bypasses the proxy", func(t *testing.T) {
		before := len(targets())
		instance, err := NewDatasource(ctx, newSettings(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		resp, _ := instance.(*Datasource).QueryData(ctx, &backend.QueryDataRequest{Queries: []backend.DataQuery{query}})
		if result := resp.Responses["A"]; result.Error != nil {
			t.Fatalf("query failed: %v", result.Error)
		}
		if after := len(targets()); after != before {
			t.Errorf("proxy was used although it is not enabled on the data source")
		}
	})
}
