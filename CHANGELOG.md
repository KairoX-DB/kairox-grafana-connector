# Changelog

All notable changes to the KairoX data source for Grafana are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.0] - 2026-12-24

### Added

- **Across series**: run the aggregators on each series on its own, then combine the series per time bucket with average, minimum, maximum, sum or count (KairoX `across_series`). Pick several to get one line for each; the legend and the alias placeholder `{{across_series}}` name the function. Needs a KairoX version newer than 1.0.4. Older servers ignore the option and mix the readings of all series, so the query then fails with a clear message instead of showing wrong numbers.
- **Skip ends** on the `gaps` aggregator (`trim`): no nulls before the first point or after the last one.
- A step-by-step guide with screenshots in the README.

### Changed

- The plugin uses the current KairoX logo.

### Fixed

- **Save & test** said "Connected to KairoX KairoX 1.0.4".
- Query editor: long aggregator rows ran off the right edge, and the "Auto sample" labels spilled out of their boxes.
- The query editor hint said that Align sampling changes the buckets. KairoX aligns buckets the same way with or without it.

## [1.1.0] - 2026-12-21

### Added

- Per-query **Time zone** (defaults to the dashboard time zone) and a data source **Default time zone** for alerting and other backend-only queries, sent to KairoX as `time_zone`. Time zone data is bundled so Windows builds resolve zone names.
- **Align end** and **Align sampling** options on range aggregators (`align_end_time`, `align_sampling`), with validation that Align start and Align end are mutually exclusive. KairoX currently parses `align_sampling` without acting on it.
- **Auto sample**: optionally add a sampling aggregator sized from the panel interval and max data points when the query has none (off by default).
- TLS options on the data source: custom CA certificate, client certificate and key (mutual TLS) and server name, plus Grafana private data source connect (secure SOCKS proxy) for Grafana Cloud.
- Metric-scoped tag name and value suggestions in the query editor, with fallback to the global lists.
- Warning notice on results when KairoX returns partial data (`X-KairoX-Partial`).
- Frames now declare the `timeseries-multi` type.
- Backend binary for 32-bit ARM Linux (`gpx_kairox_linux_arm`, Raspberry Pi OS 32-bit and other ARMv7 boards).
- Automatic releases: changing the version in `package.json` on `main` builds, tags and publishes a GitHub Release, with release notes from this changelog. Each release also has `kairox-datasource.zip`, so `releases/latest/download/kairox-datasource.zip` always serves the newest version.
- Installation guide ([docs/INSTALL.md](docs/INSTALL.md)) for Linux, Windows, macOS, Docker, Docker Compose, Kubernetes (Helm) and offline installs.

### Fixed

- Template variables with multiple values or **All** now expand correctly in tag values and group by.
- A non-integer or negative `limit` now gives a clear message instead of a raw decoding error.
- Query errors now carry the matching status (401, 403, 404, 429, 504 and others) instead of a generic one.
- The auto sample note in the editor now matches the backend: auto sample is skipped when any aggregator has a sampling window (including `gaps`, `twa`, `interpolate`, `at_time` and `duration_in_state`).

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
