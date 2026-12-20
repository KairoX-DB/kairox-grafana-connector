package plugin

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func parseQueryResponse(t *testing.T, raw string) *kairoxQueryResponse {
	t.Helper()
	var resp kairoxQueryResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("could not parse test response: %v", err)
	}
	return &resp
}

func timeValues(t *testing.T, field *data.Field) []time.Time {
	t.Helper()
	values := make([]time.Time, field.Len())
	for i := 0; i < field.Len(); i++ {
		v, ok := field.ConcreteAt(i)
		if !ok {
			t.Fatalf("time value %d is nil", i)
		}
		values[i] = v.(time.Time)
	}
	return values
}

func nullableValues(field *data.Field) []any {
	out := make([]any, field.Len())
	for i := 0; i < field.Len(); i++ {
		// ConcreteAt returns ok=false for nil pointer entries (gaps).
		if v, ok := field.ConcreteAt(i); ok {
			out[i] = v
		}
	}
	return out
}

func TestFramesFromResponseNumericUngrouped(t *testing.T) {
	resp := parseQueryResponse(t, `{
		"queries": [{
			"sample_size": 3,
			"results": [{
				"name": "cpu.load",
				"group_by": [
					{"name": "tag", "tags": ["dc"], "group": {"dc": "y"}},
					{"name": "type", "type": "number"}
				],
				"tags": {"dc": ["y"], "host": ["a", "b"]},
				"values": [[2000, 2.5], [1000, 1.5], [3000, null]]
			}]
		}]
	}`)

	frames, err := framesFromResponse(resp, "cpu.load", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(frames))
	}

	frame := frames[0]
	if frame.Name != `cpu.load{dc="y"}` {
		t.Errorf("frame name = %q", frame.Name)
	}
	if len(frame.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(frame.Fields))
	}

	timeField, valueField := frame.Fields[0], frame.Fields[1]
	if timeField.Name != "Time" || valueField.Name != "Value" {
		t.Errorf("field names = %q, %q", timeField.Name, valueField.Name)
	}
	if valueField.Config == nil || valueField.Config.DisplayNameFromDS != `cpu.load{dc="y"}` {
		t.Errorf("unexpected display name config: %+v", valueField.Config)
	}
	if len(valueField.Labels) != 1 || valueField.Labels["dc"] != "y" {
		t.Errorf("labels = %v, want only dc=y", valueField.Labels)
	}
	if valueField.Type() != data.FieldTypeNullableFloat64 {
		t.Errorf("value field type = %v, want nullable float64", valueField.Type())
	}

	times := timeValues(t, timeField)
	wantMillis := []int64{1000, 2000, 3000}
	for i, want := range wantMillis {
		if !times[i].Equal(time.UnixMilli(want)) {
			t.Errorf("time[%d] = %v, want %d ms", i, times[i], want)
		}
	}

	values := nullableValues(valueField)
	if len(values) != 3 || values[0] != 1.5 || values[1] != 2.5 || values[2] != nil {
		t.Errorf("values = %#v, want [1.5 2.5 <nil>]", values)
	}
}

func TestFramesAliasAndSingleValuedTags(t *testing.T) {
	resp := parseQueryResponse(t, `{
		"queries": [{
			"results": [{
				"name": "cpu.load",
				"group_by": [{"name": "tag", "tags": ["dc"], "group": {"dc": "y"}}],
				"tags": {"dc": ["y"], "host": ["web-1"], "env": ["prod", "staging"]},
				"values": [[1000, 1]]
			}]
		}]
	}`)

	frames, err := framesFromResponse(resp, "ignored", "CPU {{ metric }} on {{host}} ({{missing}})")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(frames) != 1 {
		t.Fatalf("expected 1 frame, got %d", len(frames))
	}

	legend := "CPU cpu.load on web-1 ({{missing}})"
	if frames[0].Name != legend {
		t.Errorf("frame name = %q, want %q", frames[0].Name, legend)
	}
	if got := frames[0].Fields[1].Config.DisplayNameFromDS; got != legend {
		t.Errorf("display name = %q, want %q", got, legend)
	}

	labels := frames[0].Fields[1].Labels
	if len(labels) != 2 || labels["dc"] != "y" || labels["host"] != "web-1" {
		t.Errorf("labels = %v, want dc=y host=web-1 (multi-valued env is omitted)", labels)
	}

	// Without an alias the legend is metric{k="v"} with sorted keys.
	plain, err := framesFromResponse(resp, "cpu.load", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := `cpu.load{dc="y", host="web-1"}`; plain[0].Name != want {
		t.Errorf("default display name = %q, want %q", plain[0].Name, want)
	}
}

func TestFramesAliasWithoutLabels(t *testing.T) {
	labels := data.Labels{"host": "a"}

	if got := displayName("cpu", "{{host}}/{{host}}", labels); got != "a/a" {
		t.Errorf("alias = %q", got)
	}
	if got := displayName("cpu", "  ", labels); got != `cpu{host="a"}` {
		t.Errorf("default = %q", got)
	}
	if got := displayName("cpu", "CPU", nil); got != "CPU" {
		t.Errorf("alias without placeholders = %q", got)
	}
	if got := displayName("cpu", "", nil); got != "cpu" {
		t.Errorf("plain metric = %q", got)
	}
}

func TestFramesEscapeLabelValues(t *testing.T) {
	labelValue := "a\"b\\c\nd"
	raw, err := json.Marshal(map[string]any{
		"queries": []any{map[string]any{
			"results": []any{map[string]any{
				"name":   "m",
				"tags":   map[string]any{"host": []string{labelValue}},
				"values": [][]any{{int64(1000), 1}},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	frames, err := framesFromResponse(parseQueryResponse(t, string(raw)), "m", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `m{host="a\"b\\c\nd"}`
	if frames[0].Name != want {
		t.Errorf("display name = %q, want %q", frames[0].Name, want)
	}
}

func TestFramesSortPointsAscending(t *testing.T) {
	resp := parseQueryResponse(t, `{
		"queries": [{
			"results": [{
				"name": "m",
				"values": [[4000, 4], [1000, 1], [3000, 3.1], [2000, 2], [3000, 3.2]]
			}]
		}]
	}`)

	frames, err := framesFromResponse(resp, "m", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	values := nullableValues(frames[0].Fields[1])
	want := []any{1.0, 2.0, 3.1, 3.2, 4.0}
	for i := range want {
		if values[i] != want[i] {
			t.Fatalf("values = %#v, want %#v", values, want)
		}
	}

	times := timeValues(t, frames[0].Fields[0])
	for i, ms := range []int64{1000, 2000, 3000, 3000, 4000} {
		if !times[i].Equal(time.UnixMilli(ms)) {
			t.Errorf("time[%d] = %v, want %d ms", i, times[i], ms)
		}
	}
}

func TestFramesBooleanAndStringSeries(t *testing.T) {
	t.Run("boolean", func(t *testing.T) {
		resp := parseQueryResponse(t, `{
			"queries": [{"results": [{
				"name": "pump.running",
				"tags": {"site": ["plant1"]},
				"values": [[1000, true], [2000, null], [3000, false]]
			}]}]
		}`)

		frames, err := framesFromResponse(resp, "pump.running", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		field := frames[0].Fields[1]
		if field.Type() != data.FieldTypeNullableBool {
			t.Fatalf("type = %v, want nullable bool", field.Type())
		}
		values := nullableValues(field)
		if len(values) != 3 || values[0] != true || values[1] != nil || values[2] != false {
			t.Errorf("values = %#v", values)
		}
	})

	t.Run("text", func(t *testing.T) {
		resp := parseQueryResponse(t, `{
			"queries": [{"results": [{
				"name": "pump.state",
				"tags": {"site": ["plant1"]},
				"values": [[1000, "RUNNING"], [2000, null], [3000, "IDLE"]]
			}]}]
		}`)

		frames, err := framesFromResponse(resp, "pump.state", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		field := frames[0].Fields[1]
		if field.Type() != data.FieldTypeNullableString {
			t.Fatalf("type = %v, want nullable string", field.Type())
		}
		values := nullableValues(field)
		if len(values) != 3 || values[0] != "RUNNING" || values[1] != nil || values[2] != "IDLE" {
			t.Errorf("values = %#v", values)
		}
	})
}

func TestFramesMixedTypesBecomeText(t *testing.T) {
	cases := []struct {
		name     string
		values   string
		want     []any
		wantType data.FieldType
	}{
		{
			name:     "number, boolean and text",
			values:   `[[1000, 1.5], [2000, true], [3000, "RUNNING"], [4000, null]]`,
			want:     []any{"1.5", "true", "RUNNING", nil},
			wantType: data.FieldTypeNullableString,
		},
		{
			name:     "number and boolean",
			values:   `[[1000, 2], [2000, false]]`,
			want:     []any{"2", "false"},
			wantType: data.FieldTypeNullableString,
		},
		{
			name:     "all nulls stay numeric",
			values:   `[[1000, null], [2000, null]]`,
			want:     []any{nil, nil},
			wantType: data.FieldTypeNullableFloat64,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := parseQueryResponse(t, `{"queries": [{"results": [{"name": "m", "values": `+tc.values+`}]}]}`)

			frames, err := framesFromResponse(resp, "m", "")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			field := frames[0].Fields[1]
			if field.Type() != tc.wantType {
				t.Fatalf("type = %v, want %v", field.Type(), tc.wantType)
			}
			values := nullableValues(field)
			for i := range tc.want {
				if values[i] != tc.want[i] {
					t.Errorf("value[%d] = %#v, want %#v", i, values[i], tc.want[i])
				}
			}
		})
	}
}

func TestFramesEmptyResults(t *testing.T) {
	cases := []struct {
		name string
		resp *kairoxQueryResponse
	}{
		{name: "nil response", resp: nil},
		{name: "no queries", resp: parseQueryResponse(t, `{"queries": []}`)},
		{name: "no results", resp: parseQueryResponse(t, `{"queries": [{"sample_size": 0, "results": []}]}`)},
		{name: "empty values", resp: parseQueryResponse(t, `{"queries": [{"results": [{"name": "unknown", "tags": {}, "values": []}]}]}`)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frames, err := framesFromResponse(tc.resp, "unknown", "")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(frames) != 0 {
				t.Fatalf("expected no frames, got %d", len(frames))
			}
		})
	}
}

func TestFramesMultipleResultsAndOtherGroupers(t *testing.T) {
	resp := parseQueryResponse(t, `{
		"queries": [{
			"results": [
				{
					"name": "m",
					"group_by": [
						{"name": "value", "range_size": 10, "group": {"group_number": 2}},
						{"name": "tag", "tags": ["host"], "group": {"host": "a"}},
						{"name": "type", "type": "number"}
					],
					"tags": {"host": ["a", "b"], "dc": ["y"]},
					"values": [[1000, 1]]
				},
				{
					"name": "",
					"group_by": [{"name": "bin", "bins": [0, 10], "group": {"bin_number": 1}}],
					"tags": {"dc": "z"},
					"values": [[2000, 2]]
				}
			]
		}]
	}`)

	frames, err := framesFromResponse(resp, "cpu", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(frames))
	}

	first := frames[0].Fields[1]
	if want := `m{dc="y", group_number="2", host="a"}`; frames[0].Name != want {
		t.Errorf("first frame name = %q, want %q", frames[0].Name, want)
	}
	if first.Labels["dc"] != "y" || first.Labels["group_number"] != "2" || first.Labels["host"] != "a" {
		t.Errorf("first frame labels = %v", first.Labels)
	}

	second := frames[1].Fields[1]
	if want := `cpu{bin_number="1", dc="z"}`; frames[1].Name != want {
		t.Errorf("second frame name = %q, want %q", frames[1].Name, want)
	}
	if second.Labels["bin_number"] != "1" || second.Labels["dc"] != "z" {
		t.Errorf("second frame labels = %v", second.Labels)
	}
}

func TestFramesRejectMalformedValues(t *testing.T) {
	cases := []struct {
		name    string
		values  string
		wantErr string
	}{
		{name: "missing value", values: `[[1000]]`, wantErr: "expected [timestamp, value]"},
		{name: "bad timestamp", values: `[["yesterday", 1]]`, wantErr: "invalid timestamp"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := parseQueryResponse(t, `{"queries": [{"results": [{"name": "m", "values": `+tc.values+`}]}]}`)
			_, err := framesFromResponse(resp, "m", "")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
