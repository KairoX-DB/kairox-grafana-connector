package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/KairoX-DB/kairox-grafana-connector/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/experimental/concurrent"
)

// maxConcurrentQueries bounds how many queries of one request run at once.
const maxConcurrentQueries = 4

// Compile-time checks that Datasource implements the backend handler contracts.
var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ backend.CallResourceHandler   = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

// Datasource is one configured KairoX data source instance.
type Datasource struct {
	settings  *models.PluginSettings
	client    *kairoxClient
	configErr error
}

// NewDatasource creates a data source instance from its Grafana settings.
//
// Invalid settings do not fail instance creation: the error is kept and shown
// by CheckHealth and by queries and resource calls, so Grafana's "Save & test"
// button displays the actual configuration problem.
func NewDatasource(ctx context.Context, settings backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	parsed, err := models.LoadPluginSettings(settings)
	if err != nil {
		return &Datasource{configErr: fmt.Errorf("could not read the data source settings: %w", err)}, nil
	}

	client, err := newKairoxClient(ctx, settings, parsed)
	if err != nil {
		return &Datasource{settings: parsed, configErr: err}, nil
	}

	return &Datasource{settings: parsed, client: client}, nil
}

// Dispose releases resources owned by the instance. The HTTP client keeps no
// persistent connections of its own beyond the shared transport, so there is
// nothing to close.
func (d *Datasource) Dispose() {}

// QueryData runs the queries of a request concurrently (at most
// maxConcurrentQueries at a time); responses are keyed by refId.
func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	return concurrent.QueryData(ctx, req, func(ctx context.Context, q concurrent.Query) backend.DataResponse {
		return d.query(ctx, q.DataQuery)
	}, maxConcurrentQueries)
}

func (d *Datasource) query(ctx context.Context, query backend.DataQuery) backend.DataResponse {
	if d.configErr != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, friendlyError(d.configErr))
	}

	qm, err := decodeQueryModel(query.JSON)
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}

	kairoxQuery, err := buildKairoxQueryWithContext(qm, query.TimeRange.From, query.TimeRange.To, queryContext{
		Interval:        query.Interval,
		MaxDataPoints:   query.MaxDataPoints,
		DefaultTimeZone: d.settings.DefaultTimeZone,
	})
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}

	result, err := d.client.Query(ctx, kairoxQuery)
	if err != nil {
		return backend.ErrDataResponse(statusForError(err), friendlyError(err))
	}

	if kairoxQuery.Metrics[0].Across != nil {
		if err := checkAcross(result); err != nil {
			return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
		}
	}

	frames, err := framesFromResponse(result, qm.Metric, qm.Alias)
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadGateway, err.Error())
	}
	frames = addPartialNotice(frames, result.Partial)

	return backend.DataResponse{Status: backend.StatusOK, Frames: frames}
}

func decodeQueryModel(raw json.RawMessage) (queryModel, error) {
	var qm queryModel
	if len(raw) == 0 {
		return qm, errors.New("query is empty: select a KairoX metric")
	}
	if err := json.Unmarshal(raw, &qm); err != nil {
		if errors.Is(err, errInvalidLimit) {
			return qm, errInvalidLimit
		}
		return qm, fmt.Errorf("could not read the query: %w", err)
	}
	return qm, nil
}

// CheckHealth verifies that KairoX is reachable and that the configured
// credentials can list metrics (/api/v1/health/check, /api/v1/version and
// /api/v1/metricnames).
func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	if d.configErr != nil {
		return &backend.CheckHealthResult{
			Status:  backend.HealthStatusError,
			Message: friendlyError(d.configErr),
		}, nil
	}

	if err := d.client.Health(ctx); err != nil {
		return &backend.CheckHealthResult{
			Status:  backend.HealthStatusError,
			Message: "KairoX health check failed: " + friendlyError(err),
		}, nil
	}

	version, err := d.client.Version(ctx)
	if err != nil {
		return &backend.CheckHealthResult{
			Status:  backend.HealthStatusError,
			Message: "KairoX is running, but the version request failed: " + friendlyError(err),
		}, nil
	}

	metrics, err := d.client.MetricNames(ctx, "")
	if err != nil {
		return &backend.CheckHealthResult{
			Status:  backend.HealthStatusError,
			Message: "KairoX is running, but listing metrics failed: " + friendlyError(err),
		}, nil
	}

	// KairoX answers "KairoX 1.0.4"; the message already names the product.
	version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(version), "KairoX"))
	message := fmt.Sprintf("Connected to KairoX. %d metrics are accessible with these credentials.", len(metrics))
	if version != "" {
		message = fmt.Sprintf("Connected to KairoX %s. %d metrics are accessible with these credentials.", version, len(metrics))
	}

	return &backend.CheckHealthResult{
		Status:  backend.HealthStatusOk,
		Message: message,
	}, nil
}

// statusForError maps KairoX and transport errors to Grafana query statuses.
func statusForError(err error) backend.Status {
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return backend.StatusBadRequest
		case http.StatusUnauthorized:
			return backend.StatusUnauthorized
		case http.StatusForbidden:
			return backend.StatusForbidden
		case http.StatusNotFound:
			return backend.StatusNotFound
		case http.StatusTooManyRequests:
			return backend.StatusTooManyRequests
		case http.StatusGatewayTimeout:
			return backend.StatusTimeout
		case http.StatusConflict:
			// The query was cancelled on the KairoX server.
			return backend.Status(http.StatusConflict)
		case http.StatusRequestEntityTooLarge:
			return backend.StatusBadRequest
		case http.StatusServiceUnavailable:
			if apiErr.isBusy() {
				// All query slots taken: a retryable overload.
				return backend.StatusTooManyRequests
			}
			return backend.Status(http.StatusServiceUnavailable)
		default:
			return backend.StatusBadGateway
		}
	}

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || os.IsTimeout(err) {
		return backend.StatusTimeout
	}

	return backend.StatusBadGateway
}
