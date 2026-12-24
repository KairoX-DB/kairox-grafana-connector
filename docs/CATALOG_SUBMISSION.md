# Grafana plugin catalog submission — KairoX data source 1.0.0

> **Note:** this sheet describes the 1.0.0 release. Version 1.1.0 is prepared in the repository but not yet released: after a 1.1.0 release is built and tagged, update the tag, commit, archive URL and checksums below for 1.1.0 before submitting.

This file is the ready-to-use submission sheet for the public (free) track of the Grafana
plugin catalog. It is reference material for a Grafana Cloud organization administrator.
It does not submit the plugin, and the plugin is **not signed or listed in the catalog yet**.

## Current status

| Item | State |
| --- | --- |
| Public source repository | https://github.com/KairoX-DB/kairox-grafana-connector |
| Release tag | `v1.0.0` at commit `4054bbe9f890ad692659b649377511f465b1621e` |
| GitHub Release | https://github.com/KairoX-DB/kairox-grafana-connector/releases/tag/v1.0.0 |
| Plugin archive | `kairox-datasource/` layout, plugin ID `kairox-datasource`, version `1.0.0` |
| Signing | **Unsigned** — initial-review archive; `GRAFANA_ACCESS_POLICY_TOKEN` is not configured in the repository |
| Catalog listing | **Not submitted / not published** |
| Plugin validator (`metadatavalid`) | Passed in the Release workflow (run 50572881851) |

The first public catalog submission does not need to be signed. Do not claim the plugin is
signed or available in the Grafana catalog until Grafana has reviewed it, granted its signature
level, and the signed archive has been published.

## Release assets and checksums

| Asset | URL | Value |
| --- | --- | --- |
| Plugin ZIP (44,961,588 bytes) | https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip | SHA-1 `a7ef51a19e333d4e2c70fac40781c5a3218b89bb` |
| SHA-1 checksum file | https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip.sha1 | SHA-1 of the ZIP |
| SHA-256 checksum file | https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip.sha256 | SHA-256 `60177805fb22abcf7865bb548efe0579362caf2258eb332c906075cbcfe38ffa` |

Verify a downloaded archive with:

```sh
sha256sum kairox-datasource-1.0.0.zip
sha1sum kairox-datasource-1.0.0.zip
```

The archive contains one top-level `kairox-datasource/` directory with `plugin.json`,
`module.js`, `gpx_kairox_{linux,darwin}_{amd64,arm64}`, `gpx_kairox_windows_amd64.exe`,
`MANIFEST.txt` (only after signing), `LICENSE`, `README.md`, `CHANGELOG.md` and `img/logo.svg`.
The Linux and macOS binaries are `0755`.

## Form fields — Submit New Plugin

Sign in to Grafana Cloud as an organization administrator, open **Org Settings → My Plugins**,
and select **Submit New Plugin**.

| Form field | Value to enter |
| --- | --- |
| How do you want to list your plugin? | **Public (free)** |
| Plugin (zip file) | `https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip` |
| MD5 or SHA1 | `a7ef51a19e333d4e2c70fac40781c5a3218b89bb` (or the URL above pointing to `kairox-datasource-1.0.0.zip.sha1`) |
| Source code | `https://github.com/KairoX-DB/kairox-grafana-connector/tree/v1.0.0` |
| Testing guidance | See the ready-to-paste text below |
| Provisioning provided for test environment | **Yes** — `provisioning/datasources/datasources.yml`, `provisioning/dashboards/`, `docker-compose.yaml` and `examples/seed-kairox.mjs` are at the tagged source URL |
| Are you affiliated with the project/product the plugin integrates with? | **Yes** if you maintain or represent KairoX; this repository is under the `KairoX-DB` organization |
| Does the plugin integrate with a commercial product? | **No** — KairoX is open source (Apache-2.0) |

The form field for the checksum accepts an MD5 or SHA-1 value (or a URL to a checksum file),
not SHA-256. Use the SHA-1 value above; the `.sha256` asset is for download verification.

### Testing guidance (ready to paste)

```text
Plugin: KairoX data source for Grafana (kairox-datasource 1.0.0). It queries a KairoX
time-series server over the KairoX REST API. No cloud service is needed; KairoX is open
source and runs locally with Docker (ghcr.io/bisudw/kairox:latest, in-memory storage by
default, REST API on port 8080).

Option A - included provisioning / development stack (fastest):
1. Check out the tagged source: https://github.com/KairoX-DB/kairox-grafana-connector/tree/v1.0.0
2. Run: npm ci && npm run build
3. Build the Linux backend for the Grafana container:
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/gpx_kairox_linux_amd64 ./pkg
4. Start the stack: docker compose up --build -d
   Grafana is at http://localhost:3000 (anonymous admin in this development stack) and
   KairoX is at http://localhost:8080. The data source "KairoX" (uid kairox) is provisioned
   against http://kairox:8080 with authentication "none", and the
   "KairoX Overview" dashboard is provisioned.
5. Seed six hours of sample data: node examples/seed-kairox.mjs
6. Open http://localhost:3000/d/kairox-overview. It shows CPU usage by host, memory used
   by host, boiler temperature by unit, and pump running state as a state timeline.
7. Check Connections > Data sources > KairoX > Save & test. Expected:
   "Connected to KairoX <version>. <N> metrics are accessible with these credentials."

Option B - existing KairoX server:
1. Make sure /api/v1/health/check is reachable from Grafana.
2. Create an API key with read access (UI: Security > API keys, permission read) and, for
   the sample data, read_write; or use a passwordless KairoX for the demo.
3. Add a KairoX data source (Connections > Data sources > Add new data source > KairoX)
   with URL http://<host>:8080 and Authentication = API key, pasting the key. Save & test.
   Provisioning YAML equivalents are in provisioning/datasources/datasources.yml.
4. For the sample dashboard, run:
   KAIROX_URL=http://localhost:8080 KAIROX_API_KEY=kx_... node examples/seed-kairox.mjs
   then import provisioning/dashboards/kairox-overview.json and select the data source
   if the provisioned uid "kairox" is not present.

What the plugin does:
- Queries POST /api/v1/datapoints/query with metric, tag filters, group by tags,
  aggregator chains, order and limit.
- The query editor searches metric names and supports aggregators (avg, percentile, rate,
  sma, filter, duration_in_state, twa and more), per-series legends from tags, and template
  variables.
- Backend plugin, works with Grafana 11.0.0+ and Grafana alerting. Credentials are kept in
  secureJsonData on the Grafana server and never sent to the browser.

Known non-blocking notes:
- The plugin ZIP is unsigned for initial review (expected). MANIFEST.txt is added after
  Grafana approves the plugin and the signature level is granted.
- The plugin ID prefix is "kairox"; the signing access policy token should be created in a
  Grafana Cloud account whose organization slug matches it.
- No screenshots are bundled yet (plugin logo only); the sample dashboard above is the
  quickest way to review the UI.
- To query KairoX with credentials enabled, use authentication "API key" (Bearer) or Basic
  auth with the API key as the password. API key "read" is enough for queries; "read_write"
  is needed only for seeding sample data.
```

### Review answers and environment notes

- **Plugin type:** data source, backend executable (`gpx_kairox`), React/TypeScript frontend.
- **Grafana compatibility:** `grafanaDependency: ">=11.0.0"`. The UI deliberately avoids
  Combobox so it works on Grafana 11; the build toolchain uses `@grafana/*` 13.2.4.
- **External dependency:** a reachable KairoX server. No internet access is needed by the
  plugin at runtime.
- **Credentials:** `secureJsonData.apiKey` or `secureJsonData.basicAuthPassword`; never
  logged or returned to the frontend. Metadata lookups run through `CallResource`.
- **Validation:** 33 frontend tests (5 Jest suites), Go unit tests for `pkg/models` and
  `pkg/plugin`, `go vet`, TypeScript typecheck, ESLint (0 errors; 12 expected deprecation
  warnings for Select components kept for Grafana 11 compatibility), and
  `plugin-validator -analyzer=metadatavalid` all pass.
- **Screenshots:** `info.screenshots` in `src/plugin.json` is empty; add real screenshots
  of the query editor and sample dashboard after review if requested.
- **Developer docs:** `CONTRIBUTING.md` covers local development, tests, packaging, signing
  and release steps. `README.md` is the consumer-facing catalog documentation.

## After approval: sign the release

1. Wait for Grafana to approve the submission and grant the plugin's signature level.
2. In Grafana Cloud, create an access policy token with scope **plugins:write** (see
   https://grafana.com/developers/plugin-tools/publish-a-plugin/sign-a-plugin#generate-an-access-policy-token).
   The plugin ID prefix `kairox` must correspond to the Grafana Cloud account/organization
   used for signing. This needs the organization administrator's Grafana Cloud login.
3. Add the token as the `GRAFANA_ACCESS_POLICY_TOKEN` Actions secret in
   `KairoX-DB/kairox-grafana-connector`.
4. Re-run the Release workflow for tag `v1.0.0` (from the Actions tab, or
   `gh workflow run release.yml -R KairoX-DB/kairox-grafana-connector -f tag=v1.0.0`).
   The workflow now runs `npm run sign`, checks `dist/MANIFEST.txt`, repackages the ZIP
   with `MANIFEST.txt` inside `kairox-datasource/`, recalculates `.sha1` and `.sha256`,
   and replaces the GitHub Release assets.
5. Confirm the release ZIP contains `kairox-datasource/MANIFEST.txt` with
   `"signatureType": "community"` (or the level Grafana assigned), and record the new
   checksums. If the catalog submission is still in review/update flow, provide the signed
   archive and checksum there; otherwise publish the signed version as instructed by the
   reviewer.

This step is manual by design: it requires an organization administrator's Grafana Cloud
login and access-policy token, which are not available in this repository or CI until the
secret is configured.

## Independent verification commands

```sh
# Health and metadata (unauthenticated example)
curl http://localhost:8080/api/v1/health/check
curl http://localhost:8080/api/v1/version
curl http://localhost:8080/api/v1/metricnames

# With an API key
curl -H "Authorization: Bearer $KAIROX_API_KEY" http://localhost:8080/api/v1/metricnames
```

```sh
# Reproduce the release checks
npm ci
npm run typecheck
npm run lint
npm run test:ci
npm run build
go vet ./pkg/...
go test -count=1 ./pkg/...
```
