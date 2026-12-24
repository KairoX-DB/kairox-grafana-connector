# KairoX data source for Grafana

Use [KairoX](https://github.com/KairoX-DB/KairoX) time series in Grafana dashboards and Explore. The KairoX data source runs all queries and metadata lookups on the Grafana server through the bundled backend, so KairoX URLs and credentials never reach the browser.

## Features

- Query KairoX metrics over a time range, with tag filters, group by, order and limit.
- Chain KairoX aggregators (average, percentile, rate, moving average, filters, and more) in the order you add them.
- Combine series per time bucket with **Across series**, for example the total of every tank's hourly average.
- Search metric and tag names from the query editor while still allowing custom values and template variables.
- Per-series legends from KairoX tags, or custom aliases with `{{tag}}` placeholders.
- Numeric, boolean and text series, multiple grouped series per query, and `null` gaps.
- Three authentication modes: none, KairoX API key (Bearer token) and HTTP Basic auth. Secrets are stored as secure JSON data and handled only by the backend.
- Configurable request timeout, default time zone, TLS options (custom CA certificate, client certificate, skip verification) and private data source connect.
- Health checks that verify connectivity, credentials and read access to metrics.
- Per-query time zone, optional automatic sampling sized from the panel, and tag suggestions scoped to the chosen metric.
- Works with Grafana alerting and Grafana Cloud.

## Requirements

- Grafana 11.0.0 or later (including Grafana Cloud).
- A reachable KairoX server with the REST API enabled (default port `8080`).
- Read access to the metrics you want to query. Either leave KairoX in a mode that does not require credentials, or create a KairoX API key (or user) with read access.

## Tutorial: your first KairoX chart

You need a running KairoX server and a Grafana you manage yourself (11.0 or later). It takes about five minutes.

### 1. Install the plugin

With Docker (Grafana 11.5 or later):

```sh
docker run -d -p 3000:3000 --name grafana \
  -e "GF_PLUGINS_PREINSTALL_SYNC=kairox-datasource@1.2.0@https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.2.0/kairox-datasource-1.2.0.zip" \
  -e "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource" \
  grafana/grafana:latest
```

For Linux packages, Windows, Kubernetes and offline installs see the [installation guide](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/docs/INSTALL.md).

Sign in to Grafana and open **Administration → Plugins and data → Plugins**. KairoX is listed as installed:

![The KairoX plugin page in Grafana](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/plugin-page.png)

### 2. Add the data source

Open **Connections → Data sources → Add new data source**, search for **KairoX** and choose it.

![Searching for KairoX in the list of data sources](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/add-data-source.png)

### 3. Connect to KairoX

1. **URL**: the KairoX server as the Grafana server sees it, for example `http://172.16.0.8:8080`. If Grafana runs in Docker, `localhost` is the container itself, so use the host's address.
2. **Authentication**: **None** when KairoX needs no login for reading, otherwise **API key** with a [read-only key](#creating-a-kairox-api-key).
3. **Default time zone** (optional): for example `Asia/Kolkata`, used by alert rules.
4. Choose **Save & test**. The green message shows the KairoX version and how many metrics Grafana can read.

![Save & test reports a working connection](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/save-and-test.png)

### 4. Query a metric

Open **Explore**, choose the KairoX data source and fill in the query. This one shows the hourly average of PM2.5 for two cities:

- **Metric**: `aqms.pm2_5`
- **Group by**: `city`, for one line per city
- **Tags**: `city` is `New Delhi` or `Mumbai`
- **Aggregators**: **Average** with a sampling of 1 hour
- **Alias**: `{{city}}`, for short legend names

![A KairoX query in Explore with its chart](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/explore-query.png)

### 5. Combine series (KairoX newer than 1.0.4)

Without a group by, the readings of all series are mixed before the aggregators run. **Across series** first aggregates each series on its own, then combines them per time bucket. Here three tanks are averaged per hour, then shown as their total, highest and lowest:

![Across series with sum, maximum and minimum](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/across-series.png)

### 6. Build a dashboard

Choose **Dashboards → New → New dashboard**, add a panel, pick the KairoX data source and use the same query. Time series, stat, gauge, bar and heatmap panels all work with KairoX data.

![An air quality dashboard on simulated data, built with the KairoX data source](https://raw.githubusercontent.com/KairoX-DB/kairox-grafana-connector/main/docs/img/dashboard.png)

If something does not work, see [Troubleshooting](#troubleshooting).

## Installation

**Full guide: [docs/INSTALL.md](docs/INSTALL.md)**: Linux, Windows, macOS, Docker, Docker Compose, Kubernetes (Helm), offline installs, upgrades and troubleshooting.

Quick install on a self-managed Grafana (Linux):

```sh
sudo grafana cli \
  --pluginUrl https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.2.0/kairox-datasource-1.2.0.zip \
  plugins install kairox-datasource
```

Release archives are unsigned until the plugin is signed through the Grafana catalog, so allow this plugin in the `[plugins]` section of `grafana.ini` (or with `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource`) and restart Grafana:

```ini
[plugins]
allow_loading_unsigned_plugins = kairox-datasource
```

Docker (Grafana 11.5 or later):

```sh
docker run -d -p 3000:3000 --name grafana \
  -e "GF_PLUGINS_PREINSTALL_SYNC=kairox-datasource@1.2.0@https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.2.0/kairox-datasource-1.2.0.zip" \
  -e "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource" \
  grafana/grafana:latest
```

Downloads are on the [releases page](https://github.com/KairoX-DB/kairox-grafana-connector/releases); [`releases/latest/download/kairox-datasource.zip`](https://github.com/KairoX-DB/kairox-grafana-connector/releases/latest/download/kairox-datasource.zip) always points to the newest release (from 1.1.0). Each release also has `.sha256` and `.sha1` checksums.

**Grafana Cloud** only runs plugins that are signed and published in the Grafana plugin catalog. Until KairoX is listed there, use a self-managed Grafana. Once it is listed, install it from **Administration → Plugins and data → Plugins**, and use [private data source connect](https://grafana.com/docs/grafana-cloud/connect-externally-hosted/private-data-source-connect/) to reach a KairoX server in your own network.

After installation, open **Connections → Data sources → Add new data source → KairoX**, or provision the data source with YAML as shown in [Provisioning](#provisioning).

## Configure the data source

| Setting | Description |
| --- | --- |
| **URL** | Root URL of your KairoX server, for example `http://localhost:8080` or `https://kairox.example.com`. If KairoX is served behind a reverse proxy under a subpath, include the subpath. The URL must use `http://` or `https://` and must not contain a query string or fragment. |
| **Authentication** | How Grafana authenticates to KairoX: **None**, **API key** or **Basic auth**. |
| **API key** | Shown when **API key** is selected. A KairoX API key (`kx_...`). Sent as `Authorization: Bearer <key>`. Stored as secure JSON data. |
| **Username** | Shown when **Basic auth** is selected. A KairoX user name, or any user name when the password field holds an API key. |
| **Password** | Shown when **Basic auth** is selected. The user's password, or an API key. Stored as secure JSON data. |
| **Default time zone** | Optional IANA time zone, for example `Asia/Kolkata`. Used for queries that have no time zone of their own, such as alerting and other backend-only queries. Empty means UTC. |
| **Skip TLS verify** | Skip TLS certificate verification for HTTPS URLs. Only use this with self-signed certificates you trust. |
| **CA certificate** | Verify the KairoX server certificate against your own CA certificate (PEM). Stored as secure JSON data. |
| **TLS client auth** | Present a client certificate (mutual TLS): paste the client certificate and key (PEM), and optionally a **Server name** to verify when it differs from the URL host. Stored as secure JSON data. |
| **Secure Socks Proxy** | Connect to KairoX through Grafana's private data source connect (PDC). Use this in Grafana Cloud when KairoX is not reachable from the internet. Requires a PDC agent in your network. |
| **Timeout** | Timeout for each KairoX request, in seconds. Default `30`, minimum `1`, maximum `300`. |

Choose **Save & test**. A successful test looks like:

```text
Connected to KairoX 1.0.4. 12 metrics are accessible with these credentials.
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
| **Across series** | Off by default. Runs the aggregators on each series on its own, then combines the series of a group per time bucket. See [Across series](#across-series). |
| **Alias** | Legend name for each series. Supports `{{tag}}` placeholders, `{{metric}}` and `{{across_series}}`. |
| **Order** | `Default (ascending)`, `Ascending` or `Descending`. Grafana always receives points sorted by ascending time. |
| **Limit** | Maximum number of points returned per series: a whole number of `0` or more. Leave empty for no limit. |
| **Time zone** | Optional IANA time zone used for calendar-based bucketing (days, weeks, months, years). Empty uses the dashboard time zone (the browser zone when the dashboard uses the browser's time), or the data source's **Default time zone** for alerting. |
| **Auto sample** | Off by default (raw points). When on, and the query has no aggregator with a sampling window, an aggregator (**Auto sample function**: `avg`, `min`, `max`, `sum`, `count`, `first` or `last`) is added with a window of the larger of the panel interval and time range ÷ max data points, aligned to the sampling window. If the query already has an aggregator with a sampling window (the range aggregators, `gaps`, `twa`, `interpolate`, `at_time` or `duration_in_state`), auto sample is skipped and the editor says so. |

Once a metric is chosen, tag name and value suggestions are limited to the tags that metric has in the selected time range. Without a metric, or if that lookup fails, the editor falls back to all tag names and values.

Queries without a metric are not sent to KairoX. Incomplete tag rows are reported in the editor and rejected by the backend with a readable message.

### Aggregators

All sampling values are whole numbers of at least `1`. Unless stated otherwise, the sampling unit defaults to minutes. The range aggregators also offer three alignment options, each sent only when enabled: **Align start** (`align_start_time`) stamps each point with its bucket start, **Align end** (`align_end_time`) with its bucket end, and **Align sampling** (`align_sampling`) is accepted for KairosDB compatibility. Align start and Align end are mutually exclusive. KairoX always aligns buckets to the start of the day, week, month or year, so results are the same with or without **Align sampling**.

| Aggregator | Parameters | Description |
| --- | --- | --- |
| `avg` | Sampling, Align start/end/sampling | Mean of each time bucket. |
| `count` | Sampling, Align start/end/sampling | Number of points in each time bucket. |
| `dev` | Sampling, Align start/end/sampling | Sample standard deviation of each time bucket. |
| `first` | Sampling, Align start/end/sampling | First value of each time bucket. |
| `last` | Sampling, Align start/end/sampling | Last value of each time bucket. |
| `least_squares` | Sampling, Align start/end/sampling | Two points on the line that best fits each time bucket. |
| `max` | Sampling, Align start/end/sampling | Largest value of each time bucket. |
| `min` | Sampling, Align start/end/sampling | Smallest value of each time bucket. |
| `sum` | Sampling, Align start/end/sampling | Sum of each time bucket. |
| `percentile` | Sampling, Align start/end/sampling, Percentile | Value at a percentile of each time bucket. Percentile must be greater than `0` and at most `1` (for example `0.95`). |
| `gaps` | Sampling, Skip ends | Adds a `null` point at the start of every empty bucket. **Skip ends** leaves out empty buckets before the first point and after the last one. |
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

### Across series

By default the readings of all series in a group are mixed, and the aggregators run on the mix. The hourly `sum` of three tanks then adds up every reading of the hour. With **Across series**, a query takes two steps:

1. The aggregators run on each series on its own.
2. For each time bucket, the values of the series are combined with **Average**, **Minimum**, **Maximum**, **Sum** or **Count**. Pick several to get one line for each, inside each group.

For three tanks that average 20, 30 and 50 in an hour, **Average** then **Sum** gives 100.

- At least one aggregator needs a sampling, so that the series share time buckets. `gaps` and `least_squares` do not count; **Auto sample** does.
- A series without a value in a bucket is left out of that bucket, not counted as 0.
- The function appears as the label `across_series`, and as `{{across_series}}` in an alias.
- It needs a KairoX version newer than 1.0.4. Older servers ignore the option and mix the readings, so the data source shows an error instead of wrong numbers.

### Legends, aliases and labels

Without an alias, a series is labelled the Prometheus way from its labels, sorted by label name:

```text
plant.cpu.usage{env="prod", host="web-01"}
```

Labels come from:

1. the tag values of the series, when the series has a single value for that tag;
2. tag values chosen by **Group by**;
3. the `group_number` or `bin_number` reported by KairoX for non-tag groupers, when present;
4. the function chosen in **Across series**, as `across_series`.

With an alias, `{{tag}}` is replaced by the value of the label with that name, and `{{metric}}` (or `{{__metric__}}`) by the metric name. For example, the alias `CPU {{host}}` becomes `CPU web-01`. Placeholders that do not match a label are left unchanged so you can see the typo in the legend.

### Template variables

Dashboard variables and template variables work in the **Metric**, tag **name**, tag **values**, **Group by** and **Alias** fields, using the usual Grafana syntax (`$host`, `${host}`, or `[[host]]`). They are interpolated before the query is sent to KairoX. Variables with multiple values or **All** are expanded to one entry each: in tag values they become a list of accepted values, and in **Group by** each value becomes a group by tag.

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

Supported `jsonData` fields are `authType` (`none`, `apiKey`, `basic`), `basicUser`, `timeoutSeconds`, `defaultTimeZone`, `tlsSkipVerify`, `tlsAuthWithCACert`, `tlsAuth`, `serverName` and `enableSecureSocksProxy`. Supported `secureJsonData` fields are `apiKey`, `basicAuthPassword`, `tlsCACert`, `tlsClientCert` and `tlsClientKey`.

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
| TLS certificate errors | Use a certificate trusted by Grafana, add your CA under **CA certificate**, or enable **Skip TLS verify** only for a self-signed certificate you control. |
| The metric list is empty | The credentials can authenticate but no metrics are visible. Check KairoX metric names and access rules; you can still type a metric name manually in the query editor. |
| A series shows `null` gaps | The `gaps` aggregator adds `null` points for empty buckets on purpose; or KairoX has no data for part of the range. |

### Error statuses

Query errors carry a status so Grafana (and alert rules) can tell them apart: `400` for invalid queries or settings and KairoX `400`/`422`/`413`; `401` and `403` for rejected or insufficient credentials; `404` for a wrong URL; `429` when KairoX is overloaded or rate limiting (all query slots busy); `504` for timeouts; `409` when the query was cancelled on the server; `503` when KairoX is unavailable; and `502` for other upstream or network failures.

### Partial data

If KairoX answers while its storage is unavailable, it returns partial points from its write-ahead log with an `X-KairoX-Partial` header. The panel shows the returned points with a warning notice, so treat the data as incomplete until the warning goes away.

## Limitations

- **Groupers:** the query editor filters and groups by tags. KairoX can also group by time, value ranges and bins; when a result or another dashboard client uses those groupers, the plugin still displays them using KairoX's `group_number`/`bin_number` labels.
- **Aggregators:** `save_as` and `score` are not available in the editor.
- **Variables:** the data source does not implement a Grafana variable query editor (see [Template variables](#template-variables)).
- **`align_sampling`:** accepted and sent, but it does not change KairoX results (see [Aggregators](#aggregators)).

## License

Apache-2.0. See [LICENSE](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/LICENSE).

Development, testing and release instructions are in [CONTRIBUTING.md](https://github.com/KairoX-DB/kairox-grafana-connector/blob/main/CONTRIBUTING.md).
