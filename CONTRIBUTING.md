# Contributing

Thanks for your interest in the KairoX data source for Grafana. This guide covers
local development, tests, building, signing, release and catalog submission.

## Repository layout

| Path | Contents |
| --- | --- |
| `src/` | Frontend (TypeScript/React): `module.ts`, `datasource.ts`, `types.ts`, `query.ts`, `utils.ts`, `components/ConfigEditor.tsx`, `components/QueryEditor.tsx`, `plugin.json`. |
| `pkg/` | Go backend: `main.go`, `models/settings.go`, `plugin/client.go`, `plugin/datasource.go`, `plugin/query.go`, `plugin/frames.go`, `plugin/resources.go` and tests. |
| `provisioning/` | Data source and dashboard provisioning used by the development stack, including the sample dashboard. |
| `examples/` | Sample data seeding script (`seed-kairox.mjs`). |
| `.config/` | Build, Jest, ESLint, TypeScript and Docker configuration. |
| `dist/` | Build output (not committed). |
| `docker-compose.yaml` | Development stack: Grafana with the plugin and KairoX. |

## Prerequisites

- **Node.js 24.15 or newer** (`.nvmrc` pins `24`) and npm 11 (the `packageManager` field pins npm).
  `@grafana/sign-plugin` v4 requires Node.js 24.15+.
- **Go 1.25.5 or newer** (see `go.mod`). Go's `GOTOOLCHAIN` may fetch the required toolchain automatically.
- Optional: **Docker** and Docker Compose for the development stack.
- Optional: [Mage](https://magefile.org/) for the `mage` targets (the raw `go build`/`go test` commands below do not need it).

## Frontend

```sh
npm install
npm run typecheck
npm run lint          # eslint --cache .; the deprecated Select warnings are expected because Select is kept for Grafana 11 compatibility
npm run test:ci
npm run build         # production bundle into dist/
```

- `npm run dev` starts webpack in watch mode.
- `npm test` runs Jest in watch mode.
- `npm run lint:fix` fixes lint and formatting issues.
- The frontend bundle uses `@grafana/*` 13.2.4 at build time while `plugin.json` declares
  `grafanaDependency: ">=11.0.0"`. Keep the frontend on `@grafana/ui` components available in
  Grafana 11; `Select`/`MultiSelect`/`AsyncSelect` are deliberately used instead of `Combobox`
  even though Grafana 13 marks them deprecated.

The production build replaces `%VERSION%` (from `package.json`), `%TODAY%` and `%PLUGIN_ID%` in
`plugin.json` and `README.md`, and copies `README.md`, `CHANGELOG.md`, `LICENSE` and `src/img/logo.svg`
into `dist/` (see `.config/bundler/copyFiles.ts`). Both `README.md` and `CHANGELOG.md` must exist
before running `npm run build`.

## Backend

```sh
go test ./pkg/...
go vet ./pkg/...
gofmt -l pkg
go build ./pkg/...
```

With Mage installed (optional):

```sh
mage test             # go test ./...
mage buildAll         # cross-compiles all supported platforms into dist/
```

Without Mage, build the platform binaries explicitly after the frontend build. The executable
name must stay `gpx_kairox` (without the platform suffix) and match `"executable"` in
`src/plugin.json`:

```sh
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/gpx_kairox_linux_amd64 ./pkg
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o dist/gpx_kairox_linux_arm64 ./pkg
CGO_ENABLED=0 GOOS=linux   GOARCH=arm GOARM=7 go build -o dist/gpx_kairox_linux_arm ./pkg
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o dist/gpx_kairox_darwin_amd64 ./pkg
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/gpx_kairox_darwin_arm64 ./pkg
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/gpx_kairox_windows_amd64.exe ./pkg
```

On PowerShell set the environment variable inline instead, for example:

```powershell
$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='amd64'
go build -o dist/gpx_kairox_linux_amd64 ./pkg
```

The webpack `output.clean.keep` pattern keeps previously built backend binaries in `dist/`, so
either order (frontend then backend, or backend then frontend) works.

Backend notes:

- `datasource.Manage("kairox-datasource", plugin.NewDatasource, ...)` must keep the plugin ID
  equal to `src/plugin.json`'s `id`.
- Invalid data source settings are intentionally not returned from `NewDatasource`. They are stored
  in `Datasource.configErr` so that **Save & test**, queries and resource calls report the real
  configuration error. Keep this behavior.
- Secret values are read only from `DecryptedSecureJSONData` in `pkg/models/settings.go`; never
  read credentials from `JSONData`.
- The HTTP client is created with the Grafana plugin SDK's `httpclient` package so Grafana's proxy,
  timeout and TLS settings behave as expected.
- KairoX errors (`{"errors":[...]}` or `{"error":"..."}`) are mapped to Grafana statuses in
  `statusForError` and get hints for 401, 403 and 404 in `friendlyError`.
- Query building (`pkg/plugin/query.go`) mirrors `src/query.ts`; when you add an aggregator or
  parameter, update both, both test suites and the aggregator table in `README.md`.

## Development stack (Docker)

The root `docker-compose.yaml` extends `.config/docker-compose-base.yaml` (Grafana) and adds a
KairoX container (in-memory backend, port `8080`). Grafana runs at <http://localhost:3000>
(`admin` / `admin`) with:

- `dist/` mounted as the `kairox-datasource` plugin directory;
- `provisioning/` mounted as `/etc/grafana/provisioning`, which provisions the KairoX data source
  (`http://kairox:8080`, authentication `none`) and the sample dashboard;
- development mode enabled and `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource`, so
  unsigned local builds load without a signature.

```sh
npm install
npm run build
# build the Linux amd64 backend binary (the Grafana container is Linux)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/gpx_kairox_linux_amd64 ./pkg
docker compose up --build -d
node examples/seed-kairox.mjs        # pushes 6h of sample data to http://localhost:8080
docker compose logs -f grafana
```

Open <http://localhost:3000/d/kairox-overview> for the sample dashboard. To test against a
different Grafana version set `GRAFANA_VERSION` (for example `GRAFANA_VERSION=11.0.0`). Stop the
stack with `docker compose down`.

The KairoX container uses its default in-memory storage, so seeded data disappears when the KairoX
container is recreated. See the [KairoX Docker documentation](https://github.com/KairoX-DB/KairoX)
for running KairoX with Cassandra.

## Tests

- Go: `go test ./pkg/...` (unit tests for settings, query building, aggregators, response/frame
  conversion, health check, resource endpoints, authentication, TLS skip verify, timeouts and error
  mapping; most use `httptest` servers).
- Frontend: `npm run test:ci` (Jest + Testing Library). Tests cover query helpers and validation,
  template variable interpolation, metadata resource calls and the configuration editor.

Add tests for new aggregators, query fields, query editor behavior and error paths in both stacks
when applicable.

## Signing and packaging

Grafana loads signed plugins by default. The first submission to the public plugin catalog may be
unsigned; after Grafana reviews the plugin and grants its signature level, sign release archives
with a Grafana Cloud access policy token that has the `plugins:write` scope (see the
[signing guide](https://grafana.com/developers/plugin-tools/publish-a-plugin/sign-a-plugin#generate-an-access-policy-token)).

```sh
npm run build
# build the platform binaries into dist/ as shown above
# make sure Linux/macOS binaries are executable:
chmod +x dist/gpx_kairox_linux_* dist/gpx_kairox_darwin_*
GRAFANA_ACCESS_POLICY_TOKEN=... npm run sign     # writes dist/MANIFEST.txt
```

`npm run sign` runs `sign-plugin` against `dist/`. It requires `dist/plugin.json` to have a
concrete version and `README.md`, `CHANGELOG.md` and `LICENSE` to be present in `dist/`.

Package the archive with a single top-level `kairox-datasource/` folder that contains the
contents of `dist/`, preserving executable permissions for the Linux and macOS binaries:

```sh
rm -rf artifacts && mkdir -p artifacts/kairox-datasource
cp -r dist/. artifacts/kairox-datasource/
(cd artifacts && zip -qr kairox-datasource-1.0.0.zip kairox-datasource)
(cd artifacts && sha256sum kairox-datasource-1.0.0.zip | cut -d' ' -f1 > kairox-datasource-1.0.0.zip.sha256)
(cd artifacts && sha1sum kairox-datasource-1.0.0.zip | cut -d' ' -f1 > kairox-datasource-1.0.0.zip.sha1)
```

The archive must preserve executable permissions for the Linux and macOS binaries; check the
extracted `zipinfo` output if you package on Windows. The GitHub Actions release job packages on
Linux, so it preserves the `chmod +x` bits.

Validate the archive before publishing:

```sh
docker run --pull=always -v "$PWD/artifacts/kairox-datasource-1.0.0.zip:/archive.zip" \
  grafana/plugin-validator-cli -analyzer=metadatavalid /archive.zip
```

## Release process

Releases are automatic. Changing the version in `package.json` on `main` publishes a release; there
is no need to create tags by hand.

The GitHub Actions setup:

- `.github/actions/build-plugin/` is the one build used by CI and Release: typecheck, lint,
  frontend tests, frontend build, Go vet, Go tests, backend binaries for Linux (amd64, arm64,
  32-bit arm), macOS (amd64, arm64) and Windows (amd64), signing when the
  `GRAFANA_ACCESS_POLICY_TOKEN` secret is set, packaging into `artifacts/` (versioned ZIP, `.sha256`,
  `.sha1`, and the same ZIP as `kairox-datasource.zip`) and the Grafana plugin validator.
- `ci.yml` runs that build on every push to `main` and every pull request, and attaches the ZIP and
  checksums to the run as an artifact for 30 days. Use it to test a change before releasing.
- `release.yml` runs on every push to `main`, on `v*` tags and by hand:
  - **Push to `main`:** if `v<package.json version>` does not exist yet, it builds, creates the tag
    at that commit and publishes a GitHub Release. If the tag exists, it does nothing.
  - **`v*` tag or manual run for a tag:** checks that the tag matches `package.json`, builds and
    publishes the release, or replaces the assets of an existing release (for example to publish a
    signed archive).
  - Release notes are taken from the version's section in `CHANGELOG.md`, with install instructions
    added. A version with a hyphen (`1.2.0-beta.1`) is published as a pre-release and does not
    become "latest".
- `is-compatible.yml` checks the frontend bundle against the latest Grafana release.
- `bundle-stats.yml` reports frontend bundle size changes on pull requests.

Release checklist:

1. Set the new version in `package.json` and `package-lock.json` with
   `npm version <x.y.z> --no-git-tag-version` (used for `%VERSION%` in `plugin.json`; never hardcode
   it in `src/plugin.json`).
2. Add a `## [x.y.z] - YYYY-MM-DD` section to `CHANGELOG.md`. Its contents become the release notes.
3. Run the checks locally: `npm run typecheck`, `npm run lint`, `npm run test:ci`, `npm run build`,
   `go vet ./pkg/...`, `go test ./pkg/...`.
4. Merge or push to `main`. The Release workflow publishes `vx.y.z` with
   `kairox-datasource-x.y.z.zip`, its `.sha256` and `.sha1`, and `kairox-datasource.zip`.
   The run's summary page links to the release.
5. **Before Grafana approves the plugin** the archive is unsigned. Smoke-test it in a clean Grafana
   with `allow_loading_unsigned_plugins = kairox-datasource` (see [docs/INSTALL.md](docs/INSTALL.md)).
6. **After Grafana approves the plugin and grants its signature level**, add the
   `GRAFANA_ACCESS_POLICY_TOKEN` repository secret (an access policy token with the `plugins:write`
   scope) and re-run the Release workflow for the tag (**Actions → Release → Run workflow**, tag
   `vx.y.z`). `npm run sign` writes `dist/MANIFEST.txt`; confirm that `MANIFEST.txt` is inside the
   extracted ZIP and that the release assets were replaced with the signed archive and updated
   checksums. Update the catalog submission with the signed archive if it is still in review.

To publish a release without changing `main` (for example from a maintenance branch), push a `v*`
tag whose version matches `package.json` on that commit.

## Submitting to the Grafana plugin catalog

Grafana Cloud only loads signed plugins that are published in the Grafana plugin catalog; private,
custom or unsigned plugins cannot be installed on Grafana Cloud. Catalog submission is started by a
Grafana Cloud organization administrator in the Grafana Cloud UI under **Org settings → My Plugins
→ Submit New Plugin** (administrator sign-in required). The free public plugin track requires:

- the plugin ZIP archive URL (or upload the ZIP, up to 200 MB);
- the MD5 or SHA-1 checksum of the ZIP archive, or a URL that points to a file containing the
  checksum (the `.sha1` release asset works; the form's checksum field does not take SHA-256);
- the public source repository URL at the exact tag, branch or commit (not the Releases page);
- testing guidance, provisioning information and review answers;
- details of any backend services or external dependencies (here: a reachable KairoX server).

The current `v1.0.0` release facts, checksums, ready-to-paste testing guidance and post-approval
signing steps are kept in [`docs/CATALOG_SUBMISSION.md`](docs/CATALOG_SUBMISSION.md).

Values for the `v1.0.0` submission:

| Field | Value |
| --- | --- |
| Plugin name | KairoX |
| Plugin ID | `kairox-datasource` |
| Plugin type | Data source (backend, Grafana 11.0+) |
| Source URL at exact tag | `https://github.com/KairoX-DB/kairox-grafana-connector/tree/v1.0.0` |
| Source archive URL | `https://github.com/KairoX-DB/kairox-grafana-connector/archive/refs/tags/v1.0.0.zip` |
| Release ZIP URL | `https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip` |
| SHA-1 checksum file (form field) | `https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip.sha1` |
| SHA-256 checksum file | `https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.0.0/kairox-datasource-1.0.0.zip.sha256` |
| License | Apache-2.0 |
| Documentation | `README.md` in this repository |

The actual hash values are inside the published checksum files. Use the SHA-1 value from the
release asset for the form field; if the release is re-created after signing, use the updated
values.

Submission and review notes:

- The catalog listing shows the README and plugin metadata from the submitted archive. Keep
  `README.md` consumer-facing (installation in Grafana, configuration, querying, provisioning,
  troubleshooting) and keep development, build and release instructions in this file.
- The first public submission does not need to be signed. Automated validation runs first
  (metadata, plugin validator checks, compatibility); a manual code review and test follow, and
  reviewers may ask for a test KairoX instance, credentials or a walkthrough. The testing guidance
  to provide is: deploy KairoX, create a read-only API key, configure the data source with the URL
  and key, run **Save & test**, seed data with `examples/seed-kairox.mjs`, and open
  `provisioning/dashboards/kairox-overview.json` to verify charts, tags, grouping and aggregators.
- After approval Grafana grants the plugin's signature level. Only then can the archive be signed
  with `GRAFANA_ACCESS_POLICY_TOKEN` and the signed release submitted/published; until that is done
  the plugin is not signed and is not installable on Grafana Cloud. Do not claim it is published or
  signed before then.
- The public free catalog track is separate from the paid Grafana Marketplace track.
- Submitting, approving and signing need the Grafana Cloud organization administrator's login and a
  `plugins:write` access policy token; these cannot be done from CI or from this repository.

## Guidelines

- Keep the backend as the only component that talks to KairoX; credentials must never be sent to
  the browser. Metadata lookups go through `CallResource` and `getResource()`.
- Keep `README.md` free of build, development and release instructions.
- Every new option needs: TypeScript type (`src/types.ts`), editor control
  (`src/components/QueryEditor.tsx` or `ConfigEditor.tsx`), Go query/settings handling, tests, and
  README documentation.
- Use `gofmt` for Go and the repository's ESLint/Prettier configuration for TypeScript.
