package plugin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }

func jsonRoundTrip(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	return out
}

func assertJSON(t *testing.T, got any, wantJSON string) {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatalf("invalid expected JSON %s: %v", wantJSON, err)
	}
	gotAny := jsonRoundTrip(t, got)
	if !reflect.DeepEqual(gotAny, want) {
		gotJSON, _ := json.MarshalIndent(gotAny, "", "  ")
		wantPretty, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("JSON mismatch\n got: %s\nwant: %s", gotJSON, wantPretty)
	}
}

func TestBuildKairoxQueryMinimal(t *testing.T) {
	from := time.UnixMilli(1767225600000)
	to := time.UnixMilli(1767226500000)

	got, err := buildKairoxQuery(queryModel{Metric: "  docs.example.temp  "}, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertJSON(t, got, `{
		"start_absolute": 1767225600000,
		"end_absolute": 1767226500000,
		"metrics": [{"name": "docs.example.temp"}]
	}`)
}

func TestBuildKairoxQueryFull(t *testing.T) {
	from := time.UnixMilli(1000)
	to := time.UnixMilli(9000)

	got, err := buildKairoxQuery(queryModel{
		Metric: "cpu.load",
		Tags: []tagFilterModel{
			{Key: "host", Values: " a, b , a, "},
			{Key: "dc", Values: "y"},
			{Key: "host", Values: "b, c"},
			{Key: " ", Values: " , "},
		},
		GroupBy: []string{"host", "", "dc", "host"},
		Aggregators: []aggregatorModel{
			{Name: "avg", SamplingValue: floatPtr(5), SamplingUnit: "minutes", AlignStartTime: true},
			{Name: "rate", Unit: "seconds"},
			{Name: "scale", Factor: floatPtr(2)},
			{Name: "percentile", Percentile: floatPtr(0.95), SamplingValue: floatPtr(1), SamplingUnit: "hours"},
		},
		Order: "DESC",
		Limit: intPtr(100),
	}, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertJSON(t, got, `{
		"start_absolute": 1000,
		"end_absolute": 9000,
		"metrics": [{
			"name": "cpu.load",
			"tags": {"host": ["a", "b", "c"], "dc": ["y"]},
			"group_by": [{"name": "tag", "tags": ["host", "dc"]}],
			"aggregators": [
				{"name": "avg", "sampling": {"value": 5, "unit": "minutes"}, "align_start_time": true},
				{"name": "rate", "unit": "seconds"},
				{"name": "scale", "factor": 2},
				{"name": "percentile", "sampling": {"value": 1, "unit": "hours"}, "percentile": 0.95}
			],
			"limit": 100,
			"order": "desc"
		}]
	}`)
}

func TestBuildKairoxQueryOrderAndLimit(t *testing.T) {
	from := time.UnixMilli(0)
	to := time.UnixMilli(1000)

	cases := []struct {
		name    string
		order   string
		limit   *int
		want    string
		wantErr string
	}{
		{name: "defaults omitted", want: `{"start_absolute":0,"end_absolute":1000,"metrics":[{"name":"m"}]} `},
		{name: "limit zero omitted", limit: intPtr(0), want: `{"start_absolute":0,"end_absolute":1000,"metrics":[{"name":"m"}]} `},
		{name: "asc", order: "asc", want: `{"start_absolute":0,"end_absolute":1000,"metrics":[{"name":"m","order":"asc"}]} `},
		{name: "desc trimmed", order: " Desc ", want: `{"start_absolute":0,"end_absolute":1000,"metrics":[{"name":"m","order":"desc"}]} `},
		{name: "limit", limit: intPtr(25), want: `{"start_absolute":0,"end_absolute":1000,"metrics":[{"name":"m","limit":25}]} `},
		{name: "invalid order", order: "sideways", wantErr: "order must be"},
		{name: "negative limit", limit: intPtr(-1), wantErr: "limit must be a whole number of 0 or more"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildKairoxQuery(queryModel{Metric: "m", Order: tc.order, Limit: tc.limit}, from, to)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertJSON(t, got, tc.want)
		})
	}
}

func TestBuildKairoxQueryValidation(t *testing.T) {
	from := time.UnixMilli(1000)
	to := time.UnixMilli(2000)

	cases := []struct {
		name    string
		query   queryModel
		wantErr string
	}{
		{name: "missing metric", query: queryModel{Metric: "  "}, wantErr: "metric is required"},
		{name: "reversed range", query: queryModel{Metric: "m"}, wantErr: "time range end must not be before its start"},
		{name: "tag values without key", query: queryModel{Metric: "m", Tags: []tagFilterModel{{Key: "", Values: "a"}}}, wantErr: "tag filter 1 has a value but no tag name"},
		{name: "tag key without values", query: queryModel{Metric: "m", Tags: []tagFilterModel{{Key: "host", Values: " , "}}}, wantErr: `tag filter "host" needs at least one value`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rangeFrom, rangeTo := from, to
			if tc.name == "reversed range" {
				rangeFrom, rangeTo = to, from
			}
			got, err := buildKairoxQuery(tc.query, rangeFrom, rangeTo)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v (result %+v)", tc.wantErr, err, got)
			}
		})
	}
}

func TestBuildAggregator(t *testing.T) {
	rangeAggregators := []string{"avg", "count", "dev", "first", "last", "least_squares", "max", "min", "sum"}
	for _, name := range rangeAggregators {
		t.Run(name+" defaults", func(t *testing.T) {
			got, err := buildAggregator(aggregatorModel{Name: name})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertJSON(t, got, `{"name":"`+name+`","sampling":{"value":1,"unit":"minutes"}}`)
		})
	}

	t.Run("gaps never sends align_start_time", func(t *testing.T) {
		got, err := buildAggregator(aggregatorModel{
			Name:           "Gaps",
			SamplingValue:  floatPtr(10),
			SamplingUnit:   "seconds",
			AlignStartTime: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertJSON(t, got, `{"name":"gaps","sampling":{"value":10,"unit":"seconds"}}`)
	})

	t.Run("avg align start", func(t *testing.T) {
		got, err := buildAggregator(aggregatorModel{
			Name:           "avg",
			SamplingValue:  floatPtr(2),
			SamplingUnit:   "hours",
			AlignStartTime: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertJSON(t, got, `{"name":"avg","sampling":{"value":2,"unit":"hours"},"align_start_time":true}`)
	})

	valid := []struct {
		name string
		in   aggregatorModel
		want string
	}{
		{name: "diff", in: aggregatorModel{Name: "diff"}, want: `{"name":"diff"}`},
		{name: "scale", in: aggregatorModel{Name: "scale", Factor: floatPtr(2.5)}, want: `{"name":"scale","factor":2.5}`},
		{name: "scale zero", in: aggregatorModel{Name: "scale", Factor: floatPtr(0)}, want: `{"name":"scale","factor":0}`},
		{name: "div", in: aggregatorModel{Name: "div", Divisor: floatPtr(4)}, want: `{"name":"div","divisor":4}`},
		{name: "rate explicit", in: aggregatorModel{Name: "rate", Unit: "minutes"}, want: `{"name":"rate","unit":"minutes"}`},
		{name: "rate default", in: aggregatorModel{Name: "rate"}, want: `{"name":"rate","unit":"seconds"}`},
		{name: "sampler", in: aggregatorModel{Name: "sampler", Unit: "hours"}, want: `{"name":"sampler","unit":"hours"}`},
		{name: "sma", in: aggregatorModel{Name: "sma", Size: intPtr(5)}, want: `{"name":"sma","size":5}`},
		{name: "trim first", in: aggregatorModel{Name: "trim", Trim: "first"}, want: `{"name":"trim","trim":"first"}`},
		{name: "trim default", in: aggregatorModel{Name: "trim"}, want: `{"name":"trim","trim":"both"}`},
		{name: "filter", in: aggregatorModel{Name: "filter", FilterOp: "gte", Threshold: floatPtr(10)}, want: `{"name":"filter","filter_op":"gte","threshold":10}`},
		{name: "filter default op", in: aggregatorModel{Name: "filter", Threshold: floatPtr(0)}, want: `{"name":"filter","filter_op":"equal","threshold":0}`},
		{name: "percentile", in: aggregatorModel{Name: "percentile", Percentile: floatPtr(1)}, want: `{"name":"percentile","sampling":{"value":1,"unit":"minutes"},"percentile":1}`},
		{name: "twa", in: aggregatorModel{Name: "twa", SamplingValue: floatPtr(5), SamplingUnit: "minutes"}, want: `{"name":"twa","sampling":{"value":5,"unit":"minutes"},"interpolation":"linear"}`},
		{name: "twa step", in: aggregatorModel{Name: "twa", SamplingValue: floatPtr(5), SamplingUnit: "minutes", Interpolation: "step"}, want: `{"name":"twa","sampling":{"value":5,"unit":"minutes"},"interpolation":"step"}`},
		{name: "interpolate", in: aggregatorModel{Name: "interpolate", SamplingValue: floatPtr(1), SamplingUnit: "hours"}, want: `{"name":"interpolate","sampling":{"value":1,"unit":"hours"},"interpolation":"linear"}`},
		{name: "at_time", in: aggregatorModel{Name: "at_time", SamplingValue: floatPtr(30), SamplingUnit: "seconds"}, want: `{"name":"at_time","sampling":{"value":30,"unit":"seconds"}}`},
		{name: "duration_in_state text", in: aggregatorModel{Name: "duration_in_state", SamplingValue: floatPtr(1), SamplingUnit: "minutes", State: "RUNNING", Unit: "seconds"}, want: `{"name":"duration_in_state","sampling":{"value":1,"unit":"minutes"},"state":"RUNNING","unit":"seconds"}`},
		{name: "duration_in_state number", in: aggregatorModel{Name: "duration_in_state", State: " 42 "}, want: `{"name":"duration_in_state","sampling":{"value":1,"unit":"minutes"},"state":42,"unit":"milliseconds"}`},
		{name: "duration_in_state bool", in: aggregatorModel{Name: "duration_in_state", State: " TRUE "}, want: `{"name":"duration_in_state","sampling":{"value":1,"unit":"minutes"},"state":true,"unit":"milliseconds"}`},
	}

	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildAggregator(tc.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertJSON(t, got, tc.want)
		})
	}

	invalid := []struct {
		name    string
		in      aggregatorModel
		wantErr string
	}{
		{name: "missing name", in: aggregatorModel{}, wantErr: "aggregator name is required"},
		{name: "unsupported", in: aggregatorModel{Name: "median"}, wantErr: `unsupported aggregator "median"`},
		{name: "percentile missing", in: aggregatorModel{Name: "percentile"}, wantErr: "needs a percentile"},
		{name: "percentile zero", in: aggregatorModel{Name: "percentile", Percentile: floatPtr(0)}, wantErr: "greater than 0 and at most 1"},
		{name: "percentile too big", in: aggregatorModel{Name: "percentile", Percentile: floatPtr(1.5)}, wantErr: "greater than 0 and at most 1"},
		{name: "sampling fractional", in: aggregatorModel{Name: "avg", SamplingValue: floatPtr(1.5), SamplingUnit: "minutes"}, wantErr: "whole number of at least 1"},
		{name: "sampling zero", in: aggregatorModel{Name: "sum", SamplingValue: floatPtr(0), SamplingUnit: "minutes"}, wantErr: "whole number of at least 1"},
		{name: "sampling negative", in: aggregatorModel{Name: "sum", SamplingValue: floatPtr(-2), SamplingUnit: "minutes"}, wantErr: "whole number of at least 1"},
		{name: "bad sampling unit", in: aggregatorModel{Name: "avg", SamplingUnit: "fortnights"}, wantErr: `unknown time unit "fortnights"`},
		{name: "scale missing factor", in: aggregatorModel{Name: "scale"}, wantErr: "needs a factor"},
		{name: "div missing divisor", in: aggregatorModel{Name: "div"}, wantErr: "needs a divisor"},
		{name: "div zero", in: aggregatorModel{Name: "div", Divisor: floatPtr(0)}, wantErr: "divisor must not be zero"},
		{name: "rate bad unit", in: aggregatorModel{Name: "rate", Unit: "lightyears"}, wantErr: `unknown time unit "lightyears"`},
		{name: "sma missing size", in: aggregatorModel{Name: "sma"}, wantErr: "needs a size of at least 1"},
		{name: "sma zero size", in: aggregatorModel{Name: "sma", Size: intPtr(0)}, wantErr: "needs a size of at least 1"},
		{name: "trim invalid", in: aggregatorModel{Name: "trim", Trim: "middle"}, wantErr: "trim must be first, last or both"},
		{name: "filter bad op", in: aggregatorModel{Name: "filter", FilterOp: "approx", Threshold: floatPtr(1)}, wantErr: "filter operation must be"},
		{name: "filter missing threshold", in: aggregatorModel{Name: "filter", FilterOp: "gt"}, wantErr: "needs a threshold"},
		{name: "twa bad interpolation", in: aggregatorModel{Name: "twa", Interpolation: "cubic"}, wantErr: "interpolation must be linear or step"},
		{name: "duration_in_state missing state", in: aggregatorModel{Name: "duration_in_state"}, wantErr: "needs a state"},
		{name: "duration_in_state bad unit", in: aggregatorModel{Name: "duration_in_state", State: "1", Unit: "parsecs"}, wantErr: `unknown time unit "parsecs"`},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildAggregator(tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v (result %v)", tc.wantErr, err, got)
			}
		})
	}
}

func TestBuildKairoxQueryWrapsAggregatorErrors(t *testing.T) {
	_, err := buildKairoxQuery(queryModel{
		Metric:      "m",
		Aggregators: []aggregatorModel{{Name: "avg"}, {Name: "div", Divisor: floatPtr(0)}},
	}, time.UnixMilli(0), time.UnixMilli(1))
	if err == nil || !strings.Contains(err.Error(), "aggregator 2 (div): divisor must not be zero") {
		t.Fatalf("unexpected error: %v", err)
	}
}
