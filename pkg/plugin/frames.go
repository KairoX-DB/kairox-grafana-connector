package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// kairoxQueryResponse is the subset of the KairoX POST /api/v1/datapoints/query
// response that the plugin turns into Grafana data frames.
type kairoxQueryResponse struct {
	Queries []kairoxQueryAnswer `json:"queries"`

	// Partial is the x-kairox-partial response header (not part of the body):
	// non-empty when KairoX answered without its storage backend.
	Partial string `json:"-"`
}

type kairoxQueryAnswer struct {
	SampleSize int            `json:"sample_size"`
	Results    []kairoxResult `json:"results"`
}

type kairoxResult struct {
	Name    string                     `json:"name"`
	GroupBy []kairoxGroupByEntry       `json:"group_by"`
	Tags    map[string]json.RawMessage `json:"tags"`
	Values  [][]json.RawMessage        `json:"values"`

	// Across is set on results combined by the across_series step.
	Across *kairoxAcrossAnswer `json:"across_series"`
}

type kairoxAcrossAnswer struct {
	Aggregator string `json:"aggregator"`
}

// acrossLabel names the across_series aggregator of a combined series. One
// group gives a series per aggregator, and only this label tells them apart.
const acrossLabel = "across_series"

var errAcrossUnsupported = errors.New("this KairoX server does not support Across series and mixed the readings of all " +
	"series instead, so the result is not shown: upgrade KairoX (1.0.4 and older do not have it), or clear Across series in the query")

// checkAcross fails when across_series was asked for but not applied. Older
// KairoX servers ignore the unknown field and answer with pooled readings:
// plausible, but wrong, numbers.
func checkAcross(resp *kairoxQueryResponse) error {
	for _, answer := range resp.Queries {
		for _, result := range answer.Results {
			if len(result.Values) > 0 && result.Across == nil {
				return errAcrossUnsupported
			}
		}
	}
	return nil
}

type kairoxGroupByEntry struct {
	Name  string                     `json:"name"`
	Group map[string]json.RawMessage `json:"group"`
}

type valueKind int

const (
	valueNull valueKind = iota
	valueNumber
	valueBool
	valueString
	valueOther
)

type pointValue struct {
	kind valueKind
	num  float64
	b    bool
	str  string
}

type point struct {
	ts    int64
	value pointValue
}

// stringValue renders a value for a text field. `stringify` is set when the
// series mixes value types, in which case numbers and booleans become text.
func (v pointValue) stringValue(stringify bool) (string, bool) {
	switch v.kind {
	case valueNull:
		return "", false
	case valueString, valueOther:
		return v.str, true
	case valueBool:
		if stringify {
			return strconv.FormatBool(v.b), true
		}
	case valueNumber:
		if stringify {
			return strconv.FormatFloat(v.num, 'g', -1, 64), true
		}
	}
	return "", false
}

// framesFromResponse converts every KairoX result of every query answer into a
// frame. Results without data points produce no frames.
func framesFromResponse(resp *kairoxQueryResponse, metric, alias string) (data.Frames, error) {
	if resp == nil {
		return nil, nil
	}

	var frames data.Frames
	for _, answer := range resp.Queries {
		for _, result := range answer.Results {
			metricName := strings.TrimSpace(result.Name)
			if metricName == "" {
				metricName = strings.TrimSpace(metric)
			}

			frame, err := frameFromResult(result, metricName, alias)
			if err != nil {
				return nil, err
			}
			if frame != nil {
				frames = append(frames, frame)
			}
		}
	}
	return frames, nil
}

func frameFromResult(result kairoxResult, metric, alias string) (*data.Frame, error) {
	points, err := parsePoints(result.Values)
	if err != nil {
		return nil, fmt.Errorf("unexpected KairoX result for metric %q: %w", metric, err)
	}
	if len(points) == 0 {
		return nil, nil
	}

	labels := resultLabels(result)
	legend := displayName(metric, alias, labels)

	times := make([]time.Time, len(points))
	for i, p := range points {
		times[i] = time.UnixMilli(p.ts).UTC()
	}

	kind, stringify := frameValueKind(points)
	var valueField *data.Field

	switch kind {
	case valueBool:
		values := make([]*bool, len(points))
		for i, p := range points {
			if p.value.kind == valueBool {
				v := p.value.b
				values[i] = &v
			}
		}
		valueField = data.NewField("Value", labels, values)

	case valueString:
		values := make([]*string, len(points))
		for i, p := range points {
			if text, ok := p.value.stringValue(stringify); ok {
				v := text
				values[i] = &v
			}
		}
		valueField = data.NewField("Value", labels, values)

	default:
		values := make([]*float64, len(points))
		for i, p := range points {
			if p.value.kind == valueNumber {
				v := p.value.num
				values[i] = &v
			}
		}
		valueField = data.NewField("Value", labels, values)
	}

	valueField.Config = &data.FieldConfig{DisplayNameFromDS: legend}

	frame := data.NewFrame(legend, data.NewField("Time", nil, times), valueField)
	frame.Meta = &data.FrameMeta{
		Type:        data.FrameTypeTimeSeriesMulti,
		TypeVersion: data.FrameTypeVersion{0, 1},
	}
	return frame, nil
}

func parsePoints(values [][]json.RawMessage) ([]point, error) {
	points := make([]point, 0, len(values))

	for i, pair := range values {
		if len(pair) < 2 {
			return nil, fmt.Errorf("data point %d has %d fields, expected [timestamp, value]", i, len(pair))
		}

		ts, err := parseTimestamp(pair[0])
		if err != nil {
			return nil, fmt.Errorf("data point %d: %w", i, err)
		}

		value, err := parsePointValue(pair[1])
		if err != nil {
			return nil, fmt.Errorf("data point %d: %w", i, err)
		}

		points = append(points, point{ts: ts, value: value})
	}

	// Grafana expects points in ascending time order; KairoX `order: desc`
	// reverses them and leaves the order for equal timestamps untouched here.
	sort.SliceStable(points, func(i, j int) bool { return points[i].ts < points[j].ts })

	return points, nil
}

func parseTimestamp(raw json.RawMessage) (int64, error) {
	var whole int64
	if err := json.Unmarshal(raw, &whole); err == nil {
		return whole, nil
	}

	var decimal float64
	if err := json.Unmarshal(raw, &decimal); err == nil {
		return int64(decimal), nil
	}

	return 0, fmt.Errorf("invalid timestamp %s", strings.TrimSpace(string(raw)))
}

func parsePointValue(raw json.RawMessage) (pointValue, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return pointValue{kind: valueNull}, nil
	}

	switch trimmed[0] {
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return pointValue{}, fmt.Errorf("invalid text value %s: %w", trimmed, err)
		}
		return pointValue{kind: valueString, str: s}, nil

	case 't', 'f':
		var b bool
		if err := json.Unmarshal(raw, &b); err == nil {
			return pointValue{kind: valueBool, b: b}, nil
		}
		return pointValue{kind: valueOther, str: trimmed}, nil

	default:
		var n float64
		if err := json.Unmarshal(raw, &n); err == nil {
			return pointValue{kind: valueNumber, num: n}, nil
		}
		return pointValue{kind: valueOther, str: trimmed}, nil
	}
}

// frameValueKind picks the Grafana field type for a series. Null entries (gaps)
// are allowed in every type. A series that mixes numbers, booleans and text is
// rendered as text so no value is lost.
func frameValueKind(points []point) (kind valueKind, stringify bool) {
	var hasNumber, hasBool, hasString, hasOther bool
	for _, p := range points {
		switch p.value.kind {
		case valueNumber:
			hasNumber = true
		case valueBool:
			hasBool = true
		case valueString:
			hasString = true
		case valueOther:
			hasOther = true
		}
	}

	switch {
	case !hasNumber && !hasBool && !hasString && !hasOther:
		// Only nulls: an empty numeric field.
		return valueNumber, false
	case hasOther:
		return valueString, true
	case hasNumber && !hasBool && !hasString:
		return valueNumber, false
	case hasBool && !hasNumber && !hasString:
		return valueBool, false
	case hasString && !hasNumber && !hasBool:
		return valueString, false
	default:
		// Mixed numbers and booleans, numbers and text, or booleans and text.
		return valueString, true
	}
}

// resultLabels collects the labels shown in the legend:
//   - tag values of the series, when the series has a single value for a tag
//   - the grouped tag value from `group_by` tag entries (takes precedence)
//   - the group number of time, value and bin groupers, when present
//   - the across_series aggregator of a combined series
func resultLabels(result kairoxResult) data.Labels {
	labels := data.Labels{}

	for _, entry := range result.GroupBy {
		isTag := entry.Name == "tag"
		for key, raw := range entry.Group {
			if key == "" {
				continue
			}
			if !isTag {
				if _, exists := labels[key]; exists {
					continue
				}
			}
			if value, ok := rawText(raw); ok {
				labels[key] = value
			}
		}
	}

	for key, raw := range result.Tags {
		if key == "" {
			continue
		}
		if _, exists := labels[key]; exists {
			continue
		}
		if values := decodeTagValues(raw); len(values) == 1 {
			labels[key] = values[0]
		}
	}

	if result.Across != nil {
		labels[acrossLabel] = result.Across.Aggregator
	}
	return labels
}

func rawText(raw json.RawMessage) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", false
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	return trimmed, true
}

func decodeTagValues(raw json.RawMessage) []string {
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}

	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}
	}

	return nil
}

var aliasPlaceholder = regexp.MustCompile(`\{\{\s*([^{}\s]+)\s*\}\}`)

var labelEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\n", `\n`,
	"\r", `\r`,
)

// displayName builds the legend for a series. Without an alias it is the
// Prometheus-style `metric{k="v", ...}` with sorted label keys. An alias may
// reference labels as {{tag}} and the metric name as {{metric}}; unknown
// placeholders are left untouched.
func displayName(metric, alias string, labels data.Labels) string {
	metric = strings.TrimSpace(metric)

	if alias = strings.TrimSpace(alias); alias != "" {
		return aliasPlaceholder.ReplaceAllStringFunc(alias, func(match string) string {
			parts := aliasPlaceholder.FindStringSubmatch(match)
			if len(parts) < 2 {
				return match
			}

			key := parts[1]
			if key == "metric" || key == "__metric__" {
				return metric
			}
			if value, ok := labels[key]; ok {
				return value
			}
			return match
		})
	}

	if len(labels) == 0 {
		return metric
	}

	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, labelEscaper.Replace(key), labelEscaper.Replace(labels[key])))
	}

	return metric + "{" + strings.Join(parts, ", ") + "}"
}

// partialNotice is the warning shown when KairoX answered from its
// write-ahead log only.
func partialNotice(partial string) data.Notice {
	return data.Notice{
		Severity: data.NoticeSeverityWarning,
		Text: fmt.Sprintf(
			"KairoX returned partial data (%s): storage was unavailable, so only recently written points are shown.",
			partial,
		),
	}
}

// addPartialNotice attaches the partial-data warning to every frame, or
// returns one empty frame carrying it when there are none.
func addPartialNotice(frames data.Frames, partial string) data.Frames {
	if partial == "" {
		return frames
	}

	if len(frames) == 0 {
		frames = data.Frames{data.NewFrame("")}
	}
	for _, frame := range frames {
		if frame.Meta == nil {
			frame.Meta = &data.FrameMeta{}
		}
		frame.Meta.Notices = append(frame.Meta.Notices, partialNotice(partial))
	}
	return frames
}
