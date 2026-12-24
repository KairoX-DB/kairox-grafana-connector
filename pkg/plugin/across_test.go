package plugin

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestAcrossSeriesRequest(t *testing.T) {
	const avg = `"aggregators":[{"name":"avg","samplingValue":1,"samplingUnit":"hours"}]`
	cases := []struct {
		name, model string
		want        string // expected across_series JSON, "" when it must be left out
		wantErr     string
	}{
		{name: "off by default", model: `{"metric":"m",` + avg + `}`},
		{name: "empty list is off", model: `{"metric":"m","acrossSeries":[],` + avg + `}`},
		{name: "one", model: `{"metric":"m","acrossSeries":["sum"],` + avg + `}`, want: `{"aggregators":["sum"]}`},
		{
			name:  "several keep their order, without repeats",
			model: `{"metric":"m","acrossSeries":["min"," MAX ","min","max"],` + avg + `}`,
			want:  `{"aggregators":["min","max"]}`,
		},
		{name: "auto sample gives the buckets", model: `{"metric":"m","acrossSeries":["avg"],"autoSample":true}`, want: `{"aggregators":["avg"]}`},
		{name: "gaps after a sampling", model: `{"metric":"m","acrossSeries":["avg"],"aggregators":[{"name":"max"},{"name":"gaps"}]}`, want: `{"aggregators":["avg"]}`},
		{name: "unknown function", model: `{"metric":"m","acrossSeries":["dev"],` + avg + `}`, wantErr: "must be avg, min, max, sum or count"},
		{name: "raw query", model: `{"metric":"m","acrossSeries":["avg"]}`, wantErr: "needs an aggregator with a sampling"},
		{name: "gaps alone", model: `{"metric":"m","acrossSeries":["avg"],"aggregators":[{"name":"gaps"}]}`, wantErr: "needs an aggregator with a sampling"},
		{name: "least_squares last", model: `{"metric":"m","acrossSeries":["avg"],"aggregators":[{"name":"avg"},{"name":"least_squares"}]}`, wantErr: "needs an aggregator with a sampling"},
	}

	answer := `{"queries":[{"results":[{"name":"m","values":[[1000,1]],"across_series":{"aggregator":"sum","series":2,"series_count":[[1000,2]]}}]}]}`
	server, last := captureServer(t, answer, nil, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: json.RawMessage(tc.model)})
			if tc.wantErr != "" {
				if result.Status != backend.StatusBadRequest || result.Error == nil || !strings.Contains(result.Error.Error(), tc.wantErr) {
					t.Fatalf("want error %q, got %+v", tc.wantErr, result)
				}
				return
			}
			if result.Error != nil {
				t.Fatal(result.Error)
			}
			got, present := last()["metrics"].([]any)[0].(map[string]any)["across_series"]
			if tc.want == "" {
				if present {
					t.Fatalf("across_series should be left out, got %v", got)
				}
				return
			}
			assertJSON(t, got, tc.want)
		})
	}
}

func TestAcrossSeriesLegends(t *testing.T) {
	answer := `{"queries":[{"results":[
		{"name":"m","group_by":[{"name":"tag","tags":["site"],"group":{"site":"a"}}],"tags":{"site":["a"],"unit":["1","2"]},"values":[[1000,1]],"across_series":{"aggregator":"min","series":2,"series_count":[[1000,2]]}},
		{"name":"m","group_by":[{"name":"tag","tags":["site"],"group":{"site":"a"}}],"tags":{"site":["a"],"unit":["1","2"]},"values":[[1000,9]],"across_series":{"aggregator":"max","series":2,"series_count":[[1000,2]]}}
	]}]}`
	server, _ := captureServer(t, answer, nil, 0)
	ds := newTestDatasource(t, server.URL, `{}`, nil)

	for alias, want := range map[string][]string{
		"":                           {`m{across_series="min", site="a"}`, `m{across_series="max", site="a"}`},
		"{{site}} {{across_series}}": {"a min", "a max"},
	} {
		model, _ := json.Marshal(map[string]any{
			"metric": "m", "alias": alias, "acrossSeries": []string{"min", "max"}, "aggregators": []any{map[string]any{"name": "avg"}},
		})
		result := runQuery(t, ds, backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: model})
		if result.Error != nil || len(result.Frames) != 2 {
			t.Fatalf("unexpected result: %+v", result)
		}
		for i, frame := range result.Frames {
			if frame.Name != want[i] {
				t.Errorf("alias %q, frame %d = %q, want %q", alias, i, frame.Name, want[i])
			}
		}
	}
}

// KairoX 1.0.4 ignores across_series and answers with pooled readings.
func TestAcrossSeriesOnOlderServer(t *testing.T) {
	model := json.RawMessage(`{"metric":"m","acrossSeries":["sum"],"aggregators":[{"name":"avg"}]}`)

	server, _ := captureServer(t, okQueryResponse, nil, 0)
	result := runQuery(t, newTestDatasource(t, server.URL, `{}`, nil), backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: model})
	if result.Error == nil || !strings.Contains(result.Error.Error(), "does not support Across series") || len(result.Frames) != 0 {
		t.Fatalf("pooled readings must not be shown: %+v", result)
	}

	// Nothing to mix up in an empty answer.
	empty, _ := captureServer(t, `{"queries":[{"results":[{"name":"m","tags":{},"values":[]}]}]}`, nil, 0)
	result = runQuery(t, newTestDatasource(t, empty.URL, `{}`, nil), backend.DataQuery{TimeRange: timeRange(0, 5000), JSON: model})
	if result.Error != nil {
		t.Fatal(result.Error)
	}
}

func TestGapsSkipEnds(t *testing.T) {
	got, err := buildAggregator(aggregatorModel{Name: "gaps", TrimEnds: true})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, got, `{"name":"gaps","sampling":{"value":1,"unit":"minutes"},"trim":true}`)
}
