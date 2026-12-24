package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/KairoX-DB/kairox-grafana-connector/pkg/models"
)

// queryModel is the part of a Grafana target that the backend understands.
type queryModel struct {
	Metric      string            `json:"metric"`
	Tags        []tagFilterModel  `json:"tags"`
	Aggregators []aggregatorModel `json:"aggregators"`
	GroupBy     []string          `json:"groupBy"`
	Alias       string            `json:"alias"`
	Order       string            `json:"order"`
	Limit       *int              `json:"-"`
	TimeZone    string            `json:"timeZone"`

	// AcrossSeries combines the aggregated series per time bucket with each of
	// these aggregators. Empty pools the points of all series, as KairosDB does.
	AcrossSeries []string `json:"acrossSeries"`

	AutoSample           bool   `json:"autoSample"`
	AutoSampleAggregator string `json:"autoSampleAggregator"`
}

// errInvalidLimit is returned for a limit that is not a whole number >= 0.
var errInvalidLimit = errors.New("limit must be a whole number of 0 or more")

// UnmarshalJSON decodes the query and turns a bad `limit` (10.5, -1, "x")
// into a friendly message instead of a raw Go unmarshal error.
func (q *queryModel) UnmarshalJSON(raw []byte) error {
	type plain queryModel
	aux := struct {
		*plain
		Limit json.RawMessage `json:"limit"`
	}{plain: (*plain)(q)}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}

	q.Limit = nil
	limit := bytes.TrimSpace(aux.Limit)
	if len(limit) == 0 || string(limit) == "null" {
		return nil
	}

	var number json.Number
	if err := json.Unmarshal(limit, &number); err != nil || limit[0] == '"' {
		return errInvalidLimit
	}
	// Accept 100 and 1e2, reject 10.5 and negatives.
	value, err := strconv.ParseFloat(number.String(), 64)
	if err != nil || value < 0 || value != math.Trunc(value) || value > math.MaxInt32 {
		return errInvalidLimit
	}
	whole := int(value)
	q.Limit = &whole
	return nil
}

type tagFilterModel struct {
	Key    string `json:"key"`
	Values string `json:"values"`
}

type aggregatorModel struct {
	Name           string   `json:"name"`
	SamplingValue  *float64 `json:"samplingValue"`
	SamplingUnit   string   `json:"samplingUnit"`
	AlignStartTime bool     `json:"alignStartTime"`
	AlignSampling  bool     `json:"alignSampling"`
	AlignEndTime   bool     `json:"alignEndTime"`
	Percentile     *float64 `json:"percentile"`
	Unit           string   `json:"unit"`
	Factor         *float64 `json:"factor"`
	Divisor        *float64 `json:"divisor"`
	Size           *int     `json:"size"`
	Trim           string   `json:"trim"`
	FilterOp       string   `json:"filterOp"`
	Threshold      *float64 `json:"threshold"`
	TrimEnds       bool     `json:"trimEnds"`
	Interpolation  string   `json:"interpolation"`
	State          string   `json:"state"`
}

// kairoxQueryRequest is the KairoX /api/v1/datapoints/query body.
type kairoxQueryRequest struct {
	StartAbsolute int64               `json:"start_absolute"`
	EndAbsolute   int64               `json:"end_absolute"`
	TimeZone      string              `json:"time_zone,omitempty"`
	Metrics       []kairoxMetricQuery `json:"metrics"`
}

type kairoxMetricQuery struct {
	Name        string              `json:"name"`
	Tags        map[string][]string `json:"tags,omitempty"`
	GroupBy     []kairoxGroupBy     `json:"group_by,omitempty"`
	Aggregators []map[string]any    `json:"aggregators,omitempty"`
	Across      *kairoxAcross       `json:"across_series,omitempty"`
	Limit       int                 `json:"limit,omitempty"`
	Order       string              `json:"order,omitempty"`
}

type kairoxAcross struct {
	Aggregators []string `json:"aggregators"`
}

type kairoxGroupBy struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

var validTimeUnits = map[string]struct{}{
	"milliseconds": {},
	"seconds":      {},
	"minutes":      {},
	"hours":        {},
	"days":         {},
	"weeks":        {},
	"months":       {},
	"years":        {},
}

// queryContext is what the Grafana request and data source settings add to a
// target: the panel's resolution and the data source's default time zone.
type queryContext struct {
	Interval        time.Duration
	MaxDataPoints   int64
	DefaultTimeZone string
}

// buildKairoxQuery converts a Grafana target into a KairoX query.
func buildKairoxQuery(q queryModel, from, to time.Time) (kairoxQueryRequest, error) {
	return buildKairoxQueryWithContext(q, from, to, queryContext{})
}

// buildKairoxQueryWithContext is buildKairoxQuery with the request context
// needed for the time zone and auto-sampling.
func buildKairoxQueryWithContext(q queryModel, from, to time.Time, qc queryContext) (kairoxQueryRequest, error) {
	metric := strings.TrimSpace(q.Metric)
	if metric == "" {
		return kairoxQueryRequest{}, errors.New("metric is required: select a KairoX metric name")
	}

	start := from.UnixMilli()
	end := to.UnixMilli()
	if end < start {
		return kairoxQueryRequest{}, errors.New("time range end must not be before its start")
	}

	metricQuery := kairoxMetricQuery{Name: metric}

	tags, err := buildTags(q.Tags)
	if err != nil {
		return kairoxQueryRequest{}, err
	}
	metricQuery.Tags = tags

	if groupBy := uniqueTrimmed(q.GroupBy); len(groupBy) > 0 {
		metricQuery.GroupBy = []kairoxGroupBy{{Name: "tag", Tags: groupBy}}
	}

	for i, aggregator := range q.Aggregators {
		built, err := buildAggregator(aggregator)
		if err != nil {
			return kairoxQueryRequest{}, fmt.Errorf("aggregator %d (%s): %w", i+1, strings.TrimSpace(aggregator.Name), err)
		}
		metricQuery.Aggregators = append(metricQuery.Aggregators, built)
	}

	if q.AutoSample && !hasSamplingAggregator(metricQuery.Aggregators) {
		auto, err := buildAutoSampleAggregator(q.AutoSampleAggregator, from, to, qc)
		if err != nil {
			return kairoxQueryRequest{}, err
		}
		metricQuery.Aggregators = append([]map[string]any{auto}, metricQuery.Aggregators...)
	}

	metricQuery.Across, err = buildAcross(q.AcrossSeries, metricQuery.Aggregators)
	if err != nil {
		return kairoxQueryRequest{}, err
	}

	timeZone, err := resolveTimeZone(q.TimeZone, qc.DefaultTimeZone)
	if err != nil {
		return kairoxQueryRequest{}, err
	}

	switch order := strings.ToLower(strings.TrimSpace(q.Order)); order {
	case "":
	case "asc", "desc":
		metricQuery.Order = order
	default:
		return kairoxQueryRequest{}, fmt.Errorf("order must be \"asc\" or \"desc\", got %q", q.Order)
	}

	if q.Limit != nil {
		if *q.Limit < 0 {
			return kairoxQueryRequest{}, errInvalidLimit
		}
		if *q.Limit > 0 {
			metricQuery.Limit = *q.Limit
		}
	}

	return kairoxQueryRequest{
		StartAbsolute: start,
		EndAbsolute:   end,
		TimeZone:      timeZone,
		Metrics:       []kairoxMetricQuery{metricQuery},
	}, nil
}

var acrossAggregators = map[string]struct{}{
	"avg": {}, "min": {}, "max": {}, "sum": {}, "count": {},
}

// buildAcross makes the across_series step, or nil when it is off. KairoX
// refuses it unless the aggregators give every series the same time buckets;
// checking here gives a message that names the editor's fields.
func buildAcross(names []string, aggregators []map[string]any) (*kairoxAcross, error) {
	var across []string
	for _, name := range uniqueTrimmed(names) {
		name = strings.ToLower(name)
		if _, ok := acrossAggregators[name]; !ok {
			return nil, fmt.Errorf("across series must be avg, min, max, sum or count, got %q", name)
		}
		if !containsString(across, name) {
			across = append(across, name)
		}
	}
	if len(across) == 0 {
		return nil, nil
	}
	if !hasSharedBuckets(aggregators) {
		return nil, errors.New("across series needs an aggregator with a sampling, such as avg, " +
			"so that all series share time buckets (gaps and least_squares do not count)")
	}
	return &kairoxAcross{Aggregators: across}, nil
}

// hasSharedBuckets reports whether the chain gives every series the same
// timestamps. least_squares returns points at each series' own times, and gaps
// only adds to the points it is given.
func hasSharedBuckets(aggregators []map[string]any) bool {
	shared := false
	for _, aggregator := range aggregators {
		switch aggregator["name"] {
		case "gaps":
		case "least_squares":
			shared = false
		default:
			if _, ok := aggregator["sampling"]; ok {
				shared = true
			}
		}
	}
	return shared
}

// resolveTimeZone picks the query's zone, then the data source default, and
// validates it. Empty means "let KairoX use UTC".
func resolveTimeZone(queryZone, defaultZone string) (string, error) {
	zone := strings.TrimSpace(queryZone)
	if zone == "" {
		zone = strings.TrimSpace(defaultZone)
	}
	if zone == "" {
		return "", nil
	}
	if err := models.ValidateTimeZone(zone); err != nil {
		return "", err
	}
	return zone, nil
}

var autoSampleAggregators = map[string]struct{}{
	"avg": {}, "min": {}, "max": {}, "sum": {}, "count": {}, "first": {}, "last": {},
}

// hasSamplingAggregator reports whether the query already downsamples: any
// aggregator carrying a `sampling` window (range aggregators, gaps, twa,
// interpolate, at_time, duration_in_state). Auto-sampling then stays out of
// the way instead of stacking a second window.
func hasSamplingAggregator(aggregators []map[string]any) bool {
	for _, aggregator := range aggregators {
		if _, ok := aggregator["sampling"]; ok {
			return true
		}
	}
	return false
}

// buildAutoSampleAggregator makes the range aggregator that downsamples a raw
// query to roughly one point per pixel: the window is the larger of Grafana's
// interval and range/maxDataPoints, in the largest exact KairoX unit.
func buildAutoSampleAggregator(name string, from, to time.Time, qc queryContext) (map[string]any, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "avg"
	}
	if _, ok := autoSampleAggregators[name]; !ok {
		return nil, fmt.Errorf("auto-sample aggregator must be one of avg, min, max, sum, count, first or last, got %q", name)
	}

	windowMs := qc.Interval.Milliseconds()
	if qc.MaxDataPoints > 0 {
		rangeMs := to.UnixMilli() - from.UnixMilli()
		if byPoints := (rangeMs + qc.MaxDataPoints - 1) / qc.MaxDataPoints; byPoints > windowMs {
			windowMs = byPoints
		}
	}
	if windowMs < 1 {
		windowMs = 1
	}

	value, unit := largestExactUnit(windowMs)
	return map[string]any{
		"name":           name,
		"sampling":       map[string]any{"value": value, "unit": unit},
		"align_sampling": true,
	}, nil
}

// largestExactUnit expresses ms in the largest of milliseconds, seconds,
// minutes, hours and days that divides it exactly.
func largestExactUnit(ms int64) (int64, string) {
	units := []struct {
		name string
		ms   int64
	}{
		{"days", 86_400_000},
		{"hours", 3_600_000},
		{"minutes", 60_000},
		{"seconds", 1000},
	}
	for _, unit := range units {
		if ms%unit.ms == 0 {
			return ms / unit.ms, unit.name
		}
	}
	return ms, "milliseconds"
}

func buildTags(filters []tagFilterModel) (map[string][]string, error) {
	var tags map[string][]string

	for i, filter := range filters {
		key := strings.TrimSpace(filter.Key)

		var values []string
		for _, raw := range strings.Split(filter.Values, ",") {
			value := strings.TrimSpace(raw)
			if value == "" || containsString(values, value) {
				continue
			}
			values = append(values, value)
		}

		if key == "" {
			if len(values) == 0 {
				continue
			}
			return nil, fmt.Errorf("tag filter %d has a value but no tag name", i+1)
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("tag filter %q needs at least one value", key)
		}

		if tags == nil {
			tags = make(map[string][]string, len(filters))
		}
		for _, value := range values {
			if !containsString(tags[key], value) {
				tags[key] = append(tags[key], value)
			}
		}
	}

	return tags, nil
}

func uniqueTrimmed(values []string) []string {
	var out []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || containsString(out, value) {
			continue
		}
		out = append(out, value)
	}
	return out
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func buildAggregator(a aggregatorModel) (map[string]any, error) {
	name := strings.ToLower(strings.TrimSpace(a.Name))
	if name == "" {
		return nil, errors.New("aggregator name is required")
	}

	out := map[string]any{"name": name}

	// Range aggregators accept sampling and the align_* flags.
	withRangeSampling := func() error {
		if a.AlignStartTime && a.AlignEndTime {
			return errors.New("align to start time and align to end time cannot be used together")
		}
		sampling, err := buildSampling(a.SamplingValue, a.SamplingUnit, "minutes")
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		out["sampling"] = sampling
		if a.AlignSampling {
			out["align_sampling"] = true
		}
		if a.AlignStartTime {
			out["align_start_time"] = true
		}
		if a.AlignEndTime {
			out["align_end_time"] = true
		}
		return nil
	}

	switch name {
	case "avg", "count", "dev", "first", "last", "least_squares", "max", "min", "sum":
		if err := withRangeSampling(); err != nil {
			return nil, err
		}

	case "gaps":
		// gaps marks empty buckets; it takes sampling and trim (no align_start_time).
		sampling, err := buildSampling(a.SamplingValue, a.SamplingUnit, "minutes")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out["sampling"] = sampling
		if a.TrimEnds {
			out["trim"] = true
		}

	case "percentile":
		if a.Percentile == nil {
			return nil, errors.New("percentile aggregator needs a percentile between 0 and 1")
		}
		if p := *a.Percentile; !(p > 0 && p <= 1) {
			return nil, fmt.Errorf("percentile must be greater than 0 and at most 1, got %v", p)
		}
		if err := withRangeSampling(); err != nil {
			return nil, err
		}
		out["percentile"] = *a.Percentile

	case "diff":
		// No parameters.

	case "scale":
		if a.Factor == nil {
			return nil, errors.New("scale aggregator needs a factor")
		}
		out["factor"] = *a.Factor

	case "div":
		if a.Divisor == nil {
			return nil, errors.New("div aggregator needs a divisor")
		}
		if *a.Divisor == 0 {
			return nil, errors.New("divisor must not be zero")
		}
		out["divisor"] = *a.Divisor

	case "rate", "sampler":
		unit, err := normaliseTimeUnit(a.Unit, "seconds")
		if err != nil {
			return nil, fmt.Errorf("%s aggregator: %w", name, err)
		}
		out["unit"] = unit

	case "sma":
		if a.Size == nil || *a.Size < 1 {
			return nil, errors.New("sma aggregator needs a size of at least 1")
		}
		out["size"] = *a.Size

	case "trim":
		trim := strings.ToLower(strings.TrimSpace(a.Trim))
		if trim == "" {
			trim = "both"
		}
		if trim != "first" && trim != "last" && trim != "both" {
			return nil, fmt.Errorf("trim must be first, last or both, got %q", a.Trim)
		}
		out["trim"] = trim

	case "filter":
		op := strings.ToLower(strings.TrimSpace(a.FilterOp))
		if op == "" {
			op = "equal"
		}
		switch op {
		case "lt", "lte", "gt", "gte", "equal", "ne":
		default:
			return nil, fmt.Errorf("filter operation must be lt, lte, gt, gte, equal or ne, got %q", a.FilterOp)
		}
		if a.Threshold == nil {
			return nil, errors.New("filter aggregator needs a threshold")
		}
		out["filter_op"] = op
		out["threshold"] = *a.Threshold

	case "twa", "interpolate":
		sampling, err := buildSampling(a.SamplingValue, a.SamplingUnit, "minutes")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out["sampling"] = sampling

		interpolation := strings.ToLower(strings.TrimSpace(a.Interpolation))
		if interpolation == "" {
			interpolation = "linear"
		}
		if interpolation != "linear" && interpolation != "step" {
			return nil, fmt.Errorf("interpolation must be linear or step, got %q", a.Interpolation)
		}
		out["interpolation"] = interpolation

	case "at_time":
		sampling, err := buildSampling(a.SamplingValue, a.SamplingUnit, "minutes")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out["sampling"] = sampling

	case "duration_in_state":
		sampling, err := buildSampling(a.SamplingValue, a.SamplingUnit, "minutes")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out["sampling"] = sampling

		unit, err := normaliseTimeUnit(a.Unit, "milliseconds")
		if err != nil {
			return nil, fmt.Errorf("duration_in_state aggregator: %w", err)
		}
		out["unit"] = unit

		state, err := parseState(a.State)
		if err != nil {
			return nil, err
		}
		out["state"] = state

	default:
		return nil, fmt.Errorf("unsupported aggregator %q", a.Name)
	}

	return out, nil
}

// buildSampling builds KairoX's {"value": n, "unit": u} relative time.
// KairoX stores the value as an integer, so fractional values are rejected.
func buildSampling(value *float64, unit string, fallbackUnit string) (map[string]any, error) {
	seconds := 1.0
	if value != nil {
		seconds = *value
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 1 || seconds != math.Trunc(seconds) {
		return nil, fmt.Errorf("sampling must be a whole number of at least 1, got %v", seconds)
	}

	normalisedUnit, err := normaliseTimeUnit(unit, fallbackUnit)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"value": int64(seconds),
		"unit":  normalisedUnit,
	}, nil
}

func normaliseTimeUnit(unit string, fallback string) (string, error) {
	normalised := strings.ToLower(strings.TrimSpace(unit))
	if normalised == "" {
		normalised = fallback
	}
	if _, ok := validTimeUnits[normalised]; !ok {
		return "", fmt.Errorf("unknown time unit %q", unit)
	}
	return normalised, nil
}

// parseState turns the duration_in_state state text into a JSON number,
// boolean or string, which is what KairoX accepts for `state`.
func parseState(raw string) (any, error) {
	state := strings.TrimSpace(raw)
	if state == "" {
		return nil, errors.New("duration_in_state aggregator needs a state (a number, true/false, or text)")
	}

	if number, err := strconv.ParseFloat(state, 64); err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
		return number, nil
	}
	switch {
	case strings.EqualFold(state, "true"):
		return true, nil
	case strings.EqualFold(state, "false"):
		return false, nil
	default:
		return state, nil
	}
}
