# Changelog

All notable changes to the KairoX data source for Grafana are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - 2026-12-19

First public release.

### Added

- KairoX data source plugin (`kairox-datasource`) for Grafana 11.0 and later.
- Backend data source for Grafana Cloud and self-managed Grafana:
  - `QueryData` for `POST /api/v1/datapoints/query` with absolute time ranges, tag filters, `group_by` tags, aggregator chains, `order` and `limit`.
  - `CheckHealth` that verifies `GET /api/v1/health/check`, reads `GET /api/v1/version` and confirms metric access through `GET /api/v1/metricnames`.
  - `CallResource` endpoints `/metrics`, `/tagnames` and `/tagvalues` used by the query editor to look up KairoX metadata without exposing credentials to the browser.
- Authentication modes: none, API key (`Authorization: Bearer`) and HTTP Basic auth. The API key and Basic auth password are read from secure JSON data.
- Configurable request timeout (default 30 seconds, maximum 300 seconds) and optional TLS certificate verification skip.
- Friendly, actionable errors for invalid settings, rejected credentials, missing permissions, wrong URLs, timeouts and KairoX errors.
- Query editor with searchable metric names, group by tags, tag filters with multiple values, aggregator chain editing, alias, order and limit.
- Aggregators: `avg`, `count`, `dev`, `first`, `last`, `least_squares`, `max`, `min`, `sum`, `percentile`, `gaps`, `diff`, `scale`, `div`, `rate`, `sampler`, `sma`, `trim`, `filter`, `duration_in_state`, `interpolate`, `twa` and `at_time`.
- Response conversion to Grafana data frames:
  - one frame per non-empty KairoX result, with `Time` and `Value` fields;
  - numeric, boolean and text values, with `null` gaps and text fallback for series with mixed value types;
  - ascending point order, even for `desc` queries;
  - labels from series tags and `group_by` entries, including `group_number` and `bin_number` from non-tag groupers;
  - Prometheus-style default legends and aliases with `{{tag}}` and `{{metric}}` placeholders.
- Template variable interpolation in the metric, alias, tag names, tag values and group by.
- Provisioning examples for data sources and dashboards, a sample "KairoX Overview" dashboard and a sample data seeding script (`examples/seed-kairox.mjs`).
- Unit tests for the Go backend and the TypeScript frontend.
- GitHub Actions workflows for CI, latest Grafana API compatibility checks, bundle statistics and releases, plus Dependabot configuration.
