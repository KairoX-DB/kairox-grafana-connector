# KairoX data source for Grafana

Use [KairoX](https://github.com/KairoX-DB/KairoX) time series in Grafana dashboards and Explore. The KairoX data source runs all queries and metadata lookups on the Grafana server through the bundled backend, so KairoX URLs and credentials never reach the browser.

## Features

- Query KairoX metrics over a time range, with tag filters, group by, order and limit.
- Chain KairoX aggregators (average, percentile, rate, moving average, filters, and more) in the order you add them.
- Search metric and tag names from the query editor while still allowing custom values and template variables.
- Per-series legends from KairoX tags, or custom aliases with `{{tag}}` placeholders.
- Numeric, boolean and text series, multiple grouped series per query, and `null` gaps.
- Three authentication modes: none, KairoX API key (Bearer token) and HTTP Basic auth. Secrets are stored as secure JSON data and handled only by the backend.
- Configurable request timeout and optional TLS certificate verification skip.
- Health checks that verify connectivity, credentials and read access to metrics.
- Works with Grafana alerting and Grafana Cloud.

## Requirements

- Grafana 11.0.0 or later (including Grafana Cloud).
- A reachable KairoX server with the REST API enabled (default port `8080`).
- Read access to the metrics you want to query. Either leave KairoX in a mode that does not require credentials, or create a KairoX API key (or user) with read access.

## Installation

Grafana Cloud only loads plugins that are published and signed in the Grafana plugin catalog.

### Grafana Cloud

1. Make sure the KairoX data source is available in the catalog for your stack. If it is not listed yet, it has not been published or enabled for your organization.
2. In Grafana, open **Connections → Data sources**, choose **Add new data source**, search for **KairoX** and select it.
3. Configure the data source as described in [Configure the data source](#configure-the-data-source) and choose **Save & test**.

A Grafana Cloud organization administrator can review plugins available to the organization under **Org settings → My Plugins**.

### Self-managed Grafana

- **From the catalog:** in Grafana open **Administration → Plugins and data → Plugins**, search for **KairoX** and choose **Install**. On the command line you can run `grafana cli plugins install kairox-datasource`.
- **From a release archive (offline or air-gapped installations):** download `kairox-datasource-<version>.zip` from the [releases page](https://github.com/KairoX-DB/kairox-grafana-connector/releases), compare its checksum with the published `.sha256` and `.sha1` files, extract it into your Grafana plugins directory (for example `/var/lib/grafana/plugins/`) so that the directory contains `kairox-datasource/plugin.json`, and restart Grafana. Grafana loads only signed plugins by default. Catalog release archives include a `MANIFEST.txt` signature; unsigned initial-review or development builds need Grafana's development mode or `allow_loading_unsigned_plugins = kairox-datasource`.

After installation, open **Connections → Data sources → Add new data source → KairoX**, or provision the data source with YAML as shown in [Provisioning](#provisioning).

## Configure the data source

| Setting | Description |
| --- | --- |
| **URL** | Root URL of your KairoX server, for example `http://localhost:8080` or `https://kairox.example.com`. If KairoX is served behind a reverse proxy under a subpath, include the subpath. The URL must use `http://` or `https://` and must not contain a query string or fragment. |
| **Authentication** | How Grafana authenticates to KairoX: **None**, **API key** or **Basic auth**. |
| **API key** | Shown when **API key** is selected. A KairoX API key (`kx_...`). Sent as `Authorization: Bearer <key>`. Stored as secure JSON data. |
| **Username** | Shown when **Basic auth** is selected. A KairoX user name, or any user name when the password field holds an API key. |
| **Password** | Shown when **Basic auth** is selected. The user's password, or an API key. Stored as secure JSON data. |
| **Skip TLS verify** | Skip TLS certificate verification for HTTPS URLs. Only use this with self-signed certificates you trust. |
| **Timeout** | Timeout for each KairoX request, in seconds. Default `30`, minimum `1`, maximum `300`. |

Choose **Save & test**. A successful test looks like:

```text
Connected to KairoX 0.1.0. 12 metrics are accessible with these credentials.
```

The health check calls `GET /api/v1/health/check`, reads the server version from `GET /api/v1/version`, and lists metrics with `GET /api/v1/metricnames`. It succeeds only when all three work with the configured URL and credentials.

If the settings are incomplete or invalid (for example a URL without a scheme, or **API key** selected without a key), the configuration is still saved so that **Save & test**, queries and the query editor show the actual problem instead of hiding it.

### Creating a KairoX API key

Create a dedicated key per Grafana instance and give it read access only. In the KairoX web UI open **Security → API keys** and create a key with the `read` permission (optionally limited to metric patterns such as `plant1.*`), or use the KairoX REST API:

```sh
curl -u admin:"$ADMIN_PASSWORD" -X POST http://localhost:8080/api/v1/apikeys \
  -H 'Content-Type: application/json' \
  -d '{"name":"grafana-readonly","permission":"read"}'
```

The response contains the new key (`kx_...`) once; KairoX stores only its hash. Paste it into the **API key** field of the data source.

Basic auth also works with an API key: enter any user name and use the API key as the password. Use Basic auth with a user name and password only when that account has read access to the metrics you want to query.

## Query editor

| Field | Description |
| --- | --- |
| **Metric** | KairoX metric name. Start typing to search KairoX metric names; custom names and template variables are accepted. |
| **Group by** | Tag names. KairoX returns one series per combination of values of these tags; each series becomes its own Grafana series (and legend entry). |
| **Tags** | Tag filters. Each row is a tag name and one or more accepted values. Separate multiple values with commas; choose several values to accept any of them. A series must match every filter row. |
| **Aggregators** | Aggregators applied by KairoX in the order listed, top to bottom. See [Aggregators](#aggregators). |
| **Alias** | Legend name for each series. Supports `{{tag}}` placeholders and `{{metric}}`. |
| **Order** | `Default (ascending)`, `Ascending` or `Descending`. Grafana always receives points sorted by ascending time. |
| **Limit** | Maximum number of points returned per series. Leave empty for no limit. |

Queries without a metric are not sent to KairoX. Incomplete tag rows are reported in the editor and rejected by the backend with a readable message.

### Aggregators

All sampling values are whole numbers of at least `1`. Unless stated otherwise, the sampling unit defaults to minutes. `Align start` can only be enabled for the range aggregators that support it; it is sent as `align_start_time: true` only when enabled.

| Aggregator | Parameters | Description |
| --- | --- | --- |
| `avg` | Sampling, Align start | Mean of each time bucket. |
| `count` | Sampling, Align start | Number of points in each time bucket. |
| `dev` | Sampling, Align start | Sample standard deviation of each time bucket. |
| `first` | Sampling, Align start | First value of each time bucket. |
| `last` | Sampling, Align start | Last value of each time bucket. |
| `least_squares` | Sampling, Align start | Two points on the line that best fits each time bucket. |
| `max` | Sampling, Align start | Largest value of each time bucket. |
| `min` | Sampling, Align start | Smallest value of each time bucket. |
| `sum` | Sampling, Align start | Sum of each time bucket. |
| `percentile` | Sampling, Align start, Percentile | Value at a percentile of each time bucket. Percentile must be greater than `0` and at most `1` (for example `0.95`). |
| `gaps` | Sampling | Adds a `null` point at the start of every empty bucket. |
| `diff` | None | Difference from the previous point. |
| `scale` | Factor | Multiplies each value by the factor. |
| `div` | Divisor | Divides each value by the divisor. The divisor must not be zero. |
| `rate` | Result unit | Change per unit of time between consecutive points. The result unit defaults to seconds. |
| `sampler` | Result unit | Scales each value to a per-unit amount over the time since the previous point. The result unit defaults to seconds. |
| `sma` | Size | Simple moving average of the last `Size` points. Size is a whole number of at least `1`. |
| `trim` | Trim | Drops the `first`, `last` or `both` endpoints of the series. Defaults to `both`. |
| `filter` | Condition, Threshold | Drops points for which the comparison with the threshold is true, and keeps the rest. Conditions: `lt`, `lte`, `gt`, `gte`, `equal`, `ne` (the editor pre-selects `gt`; KairoX itself defaults to `equal` when no condition is sent). |
| `duration_in_state` | Sampling, State, Result unit | How long the value equalled a state in each bucket. `State` accepts a number (`1`), `true`/`false`, or text (`RUNNING`), and is sent to KairoX with the matching JSON type. The result unit defaults to milliseconds. |
| `interpolate` | Sampling, Interpolation | Value at each bucket start, interpolated between surrounding points. Interpolation is `linear` (default) or `step`. |
| `twa` | Sampling, Interpolation | Time-weighted average of each bucket, interpolated as `linear` (default) or `step`. |
| `at_time` | Sampling | Value at each bucket start, holding the last point before it. |

Sampling and result units are `milliseconds`, `seconds`, `minutes`, `hours`, `days`, `weeks`, `months` and `years`. The `save_as` and `score` KairoX aggregators are not exposed, because the first writes data and the second requires a list of thresholds.

### Legends, aliases and labels

Without an alias, a series is labelled the Prometheus way from its labels, sorted by label name:

```text
plant.cpu.usage{env="prod", host="web-01"}
```

Labels come from:

1. the tag values of the series, when the series has a single value for that tag;
2. tag values chosen by **Group by**;
3. the `group_number` or `bin_number` reported by KairoX for non-tag groupers, when present.

With an alias, `{{tag}}` is replaced by the value of the label with that name, and `{{metric}}` (or `{{__metric__}}`) by the metric name. For example, the alias `CPU {{host}}` becomes `CPU web-01`. Placeholders that do not match a label are left unchanged so you can see the typo in the legend.

### Template variables

Dashboard variables and template variables work in the **Metric**, tag **name**, tag **values**, **Group by** and **Alias** fields, using the usual Grafana syntax (`$host`, `${host}`, or `[[host]]`). They are interpolated before the query is sent to KairoX.

Template variables are not interpolated inside aggregator parameters, **Order** or **Limit**; those accept numbers and fixed options only. The data source does not provide a variable query editor, so use custom, text box, query (from another data source such as Prometheus or a SQL data source) or other variable types to build dashboard variables.

## Provisioning

Data sources can be provisioned with YAML. Store the API key in `secureJsonData`; it is encrypted by Grafana and never exposed to the browser.

```yaml
apiVersion: 1

datasources:
  - name: KairoX
    type: kairox-datasource
    uid: kairox
    access: proxy
    url: http://kairox:8080
    isDefault: true
    editable: true
    jsonData:
      authType: apiKey
      timeoutSeconds: 30
      tlsSkipVerify: false
    secureJsonData:
      apiKey: $KAIROX_API_KEY
```

Supported `jsonData` fields are `authType` (`none`, `apiKey`, `basic`), `basicUser`, `tlsSkipVerify` and `timeoutSeconds`. Supported `secureJsonData` fields are `apiKey` and `basicAuthPassword`.

The repository's [`provisioning/datasources/datasources.yml`](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/provisioning/datasources/datasources.yml) is a ready-to-use example for a passwordless development server, with the API key and Basic auth variants in comments.

## Sample dashboard and sample data

- [`provisioning/dashboards/kairox-overview.json`](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/provisioning/dashboards/kairox-overview.json) is a sample dashboard ("KairoX Overview") with CPU, memory, boiler temperature and pump state panels. Import it with **Dashboards → New → Import**, or let the provisioning provider in `provisioning/dashboards/` load it.
- [`examples/seed-kairox.mjs`](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/examples/seed-kairox.mjs) pushes six hours of sample data for those panels to KairoX using the write API:
  - `plant.cpu.usage` and `plant.memory.used` with tags `host` (`web-01`, `web-02`) and `env=prod`;
  - `plant.boiler.temperature` with tags `site=north` and `unit` (`b1`, `b2`);
  - `plant.pump.running` (boolean) with tags `site=north` and `pump` (`p-01`, `p-02`);
  - `plant.valve.state` (text: `OPEN`/`CLOSED`) with tags `site=north` and `valve=v-01`.

```sh
KAIROX_URL=http://localhost:8080 KAIROX_API_KEY=kx_... node examples/seed-kairox.mjs
```

If KairoX runs in a mode that does not require authentication, omit `KAIROX_API_KEY`. The key needs write permission for the sample metrics.

## Troubleshooting

| Symptom | Things to check |
| --- | --- |
| `KairoX returned HTTP 401` | The configured credentials were rejected. Check the API key or user name and password. If KairoX runs in `authenticated` or `mixed` mode, credentials are required. |
| `KairoX returned HTTP 403` | Authentication worked, but the credentials may not read the requested metrics. Check the API key's permission (`read` or `read_write`), its metric patterns, and KairoX access rules. |
| `KairoX returned HTTP 404` | The URL usually points to the wrong place. It must be the root of the KairoX server (or its reverse-proxy subpath), without `/api/v1` and without a query string. |
| `KairoX returned HTTP 503` or connection errors | KairoX, its storage (Cassandra) or the network path is unavailable. Check `GET <url>/api/v1/health/check` and KairoX's own logs. |
| Requests time out | Raise **Timeout** (up to 300 seconds), narrow the time range or add tag filters, or increase the request timeout on the KairoX/Cassandra side. |
| TLS certificate errors | Use a certificate trusted by Grafana, or enable **Skip TLS verify** only for a self-signed certificate you control. |
| The metric list is empty | The credentials can authenticate but no metrics are visible. Check KairoX metric names and access rules; you can still type a metric name manually in the query editor. |
| A series shows `null` gaps | The `gaps` aggregator adds `null` points for empty buckets on purpose; or KairoX has no data for part of the range. |

## Limitations

- **Groupers:** the query editor filters and groups by tags. KairoX can also group by time, value ranges and bins; when a result or another dashboard client uses those groupers, the plugin still displays them using KairoX's `group_number`/`bin_number` labels.
- **Aggregators:** `save_as` and `score` are not available in the editor.
- **Variables:** the data source does not implement a Grafana variable query editor (see [Template variables](#template-variables)).
- **Partial results:** if KairoX answers a query while Cassandra is unavailable, it returns partial points from its write-ahead log with an `X-KairoX-Partial` header. The plugin displays the returned points but does not currently surface that header as a warning.

## License

Apache-2.0. See [LICENSE](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/LICENSE).

Development, testing and release instructions are in [CONTRIBUTING.md](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/CONTRIBUTING.md).
