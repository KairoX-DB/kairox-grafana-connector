# Install the KairoX data source in Grafana

This guide installs the KairoX data source plugin (`kairox-datasource`) into Grafana and connects it to a KairoX server. It covers Linux, Windows, macOS, Docker, Kubernetes (Helm) and offline installs.

- [Before you start](#before-you-start)
- [Download](#download)
- [Install](#install)
  - [Linux, Windows or macOS with the Grafana CLI](#linux-windows-or-macos-with-the-grafana-cli)
  - [From the ZIP file (offline or air-gapped)](#from-the-zip-file-offline-or-air-gapped)
  - [Docker](#docker)
  - [Docker Compose](#docker-compose)
  - [Kubernetes with the Grafana Helm chart](#kubernetes-with-the-grafana-helm-chart)
  - [Grafana Cloud](#grafana-cloud)
- [Allow the unsigned plugin](#allow-the-unsigned-plugin)
- [Restart Grafana and check the plugin](#restart-grafana-and-check-the-plugin)
- [Add the KairoX data source](#add-the-kairox-data-source)
- [Upgrade](#upgrade)
- [Uninstall](#uninstall)
- [Troubleshooting](#troubleshooting)

## Before you start

You need:

- **Grafana 11.0 or later**, self-managed (Linux, Windows, macOS, Docker or Kubernetes). For Grafana Cloud, see [Grafana Cloud](#grafana-cloud).
- **A KairoX server** that the Grafana server can reach over HTTP or HTTPS (default port `8080`). The plugin's backend runs on the Grafana server, so it is the Grafana server, not your browser, that must reach KairoX.
- **Read access to your metrics.** Either KairoX runs without authentication, or you have a KairoX API key (or a user and password) with read access.
- **Admin rights on the Grafana server** to install plugins, edit the Grafana configuration and restart Grafana.

The plugin includes backend binaries for:

| Platform                                                            | Binary                                                |
| ------------------------------------------------------------------- | ----------------------------------------------------- |
| Linux x86-64                                                        | `gpx_kairox_linux_amd64`                              |
| Linux ARM 64-bit (Raspberry Pi OS 64-bit, AWS Graviton)             | `gpx_kairox_linux_arm64`                              |
| Linux ARM 32-bit (Raspberry Pi OS 32-bit, ARMv7 boards; from 1.1.0) | `gpx_kairox_linux_arm`                                |
| Windows x86-64                                                      | `gpx_kairox_windows_amd64.exe`                        |
| macOS Intel / Apple Silicon                                         | `gpx_kairox_darwin_amd64` / `gpx_kairox_darwin_arm64` |

## Download

Every release is published on the [GitHub releases page](https://github.com/KairoX-DB/kairox-grafana-connector/releases). Each release has:

| File                                              | What it is                                                |
| ------------------------------------------------- | --------------------------------------------------------- |
| `kairox-datasource-<version>.zip`                 | The plugin. It contains one folder, `kairox-datasource/`. |
| `kairox-datasource-<version>.zip.sha256`, `.sha1` | Checksums of the ZIP.                                     |
| `kairox-datasource.zip`                           | The same ZIP under a fixed name (from 1.1.0).             |

Two kinds of link are useful:

- **A fixed version** (recommended for servers, so upgrades are deliberate):
  `https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip`
- **Always the newest release** (from 1.1.0):
  `https://github.com/KairoX-DB/kairox-grafana-connector/releases/latest/download/kairox-datasource.zip`

The examples below use version `1.1.0`. Replace it with the version you want.

To check a download, compare its SHA-256 with the `.sha256` file of the release:

```sh
# Linux / macOS
sha256sum kairox-datasource-1.1.0.zip     # macOS: shasum -a 256 kairox-datasource-1.1.0.zip
cat kairox-datasource-1.1.0.zip.sha256
```

```powershell
# Windows PowerShell
(Get-FileHash .\kairox-datasource-1.1.0.zip -Algorithm SHA256).Hash.ToLower()
Get-Content .\kairox-datasource-1.1.0.zip.sha256
```

The two values must be identical.

## Install

Pick the method that matches how you run Grafana. All of them end with the same two steps: [allow the unsigned plugin](#allow-the-unsigned-plugin) (until the plugin is signed) and [restart Grafana](#restart-grafana-and-check-the-plugin).

### Linux, Windows or macOS with the Grafana CLI

The Grafana CLI downloads the ZIP and puts it in Grafana's plugins folder.

**Linux** (deb/rpm packages):

```sh
sudo grafana cli \
  --pluginUrl https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip \
  plugins install kairox-datasource
```

On older installs the command is `grafana-cli` instead of `grafana cli`.

**Windows** (PowerShell as Administrator, in the Grafana `bin` folder, for example `C:\Program Files\GrafanaLabs\grafana\bin`):

```powershell
.\grafana.exe cli --pluginUrl https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip plugins install kairox-datasource
```

If your Grafana version has no `grafana.exe cli`, use `.\grafana-cli.exe` with the same arguments.

**macOS** (Homebrew):

```sh
grafana cli --homepath "$(brew --prefix grafana)/share/grafana" \
  --pluginUrl https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip \
  plugins install kairox-datasource
```

If the CLI installs into the wrong folder, add `--pluginsDir <your plugins folder>` (see the table in the next section).

Then [allow the unsigned plugin](#allow-the-unsigned-plugin) and [restart Grafana](#restart-grafana-and-check-the-plugin).

### From the ZIP file (offline or air-gapped)

Use this when the Grafana server has no internet access, or when you prefer to copy files yourself.

1. Download `kairox-datasource-1.1.0.zip` on any computer and [check its checksum](#download).
2. Copy it to the Grafana server.
3. Extract it into Grafana's plugins folder, so that the folder contains `kairox-datasource/plugin.json`:

   | Grafana install                | Plugins folder                                                                                           |
   | ------------------------------ | -------------------------------------------------------------------------------------------------------- |
   | Linux (deb/rpm)                | `/var/lib/grafana/plugins`                                                                               |
   | Docker image                   | `/var/lib/grafana/plugins`                                                                               |
   | Windows installer              | `<Grafana install folder>\data\plugins`, for example `C:\Program Files\GrafanaLabs\grafana\data\plugins` |
   | macOS Homebrew (Apple Silicon) | `/opt/homebrew/var/lib/grafana/plugins`                                                                  |
   | macOS Homebrew (Intel)         | `/usr/local/var/lib/grafana/plugins`                                                                     |
   | Anything else                  | the `plugins` setting under `[paths]` in your Grafana configuration                                      |

   Linux:

   ```sh
   sudo unzip -o kairox-datasource-1.1.0.zip -d /var/lib/grafana/plugins/
   sudo chown -R grafana:grafana /var/lib/grafana/plugins/kairox-datasource
   ```

   Windows PowerShell (as Administrator):

   ```powershell
   Expand-Archive .\kairox-datasource-1.1.0.zip -DestinationPath "C:\Program Files\GrafanaLabs\grafana\data\plugins" -Force
   ```

   You should end up with `.../plugins/kairox-datasource/plugin.json`, not `.../plugins/kairox-datasource/kairox-datasource/plugin.json`.

4. If you extracted the ZIP on Windows and then copied the folder to a Linux or macOS server, the backend binaries lose their "executable" flag. Restore it:

   ```sh
   sudo chmod +x /var/lib/grafana/plugins/kairox-datasource/gpx_kairox_*
   ```

5. [Allow the unsigned plugin](#allow-the-unsigned-plugin) and [restart Grafana](#restart-grafana-and-check-the-plugin).

### Docker

The official Grafana image can install the plugin when the container starts.

**Grafana 11.5 or later** (`GF_PLUGINS_PREINSTALL_SYNC` installs it before Grafana finishes starting, so provisioned data sources work on first start):

```sh
docker run -d --name grafana -p 3000:3000 \
  -e "GF_PLUGINS_PREINSTALL_SYNC=kairox-datasource@1.1.0@https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip" \
  -e "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource" \
  -v grafana-data:/var/lib/grafana \
  grafana/grafana:latest
```

The format is `<plugin id>@<version>@<URL of the ZIP>`. If your image does not know `GF_PLUGINS_PREINSTALL_SYNC`, use `GF_PLUGINS_PREINSTALL` with the same value.

**Grafana 11.0 to 11.4:**

```sh
docker run -d --name grafana -p 3000:3000 \
  -e "GF_INSTALL_PLUGINS=https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip;kairox-datasource" \
  -e "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource" \
  -v grafana-data:/var/lib/grafana \
  grafana/grafana:11.4.0
```

**Offline Docker:** extract the ZIP on the host and mount the folder instead of downloading at start:

```sh
unzip kairox-datasource-1.1.0.zip -d ./grafana-plugins/
docker run -d --name grafana -p 3000:3000 \
  -v "$PWD/grafana-plugins/kairox-datasource:/var/lib/grafana/plugins/kairox-datasource:ro" \
  -e "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource" \
  grafana/grafana:latest
```

### Docker Compose

A complete Grafana with the plugin and a provisioned KairoX data source:

```yaml
services:
  grafana:
    image: grafana/grafana:latest
    ports:
      - '3000:3000'
    environment:
      GF_PLUGINS_PREINSTALL_SYNC: kairox-datasource@1.1.0@https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip
      GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS: kairox-datasource
      KAIROX_API_KEY: ${KAIROX_API_KEY}
    volumes:
      - grafana-data:/var/lib/grafana
      - ./provisioning/datasources:/etc/grafana/provisioning/datasources:ro

volumes:
  grafana-data:
```

Put the data source file from [Add the data source with provisioning](#add-the-data-source-with-provisioning) in `./provisioning/datasources/kairox.yaml`, set `KAIROX_API_KEY` in your shell or a `.env` file, and run `docker compose up -d`.

This repository's own `docker-compose.yaml` starts Grafana and KairoX for plugin development; it loads the plugin you built locally (`dist/`) instead of downloading a release.

### Kubernetes with the Grafana Helm chart

In the `values.yaml` of the [Grafana Helm chart](https://github.com/grafana/helm-charts/tree/main/charts/grafana):

```yaml
plugins:
  - https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v1.1.0/kairox-datasource-1.1.0.zip;kairox-datasource

grafana.ini:
  plugins:
    allow_loading_unsigned_plugins: kairox-datasource

# Optional: provision the data source (the API key comes from a Kubernetes secret).
envFromSecret: kairox-credentials # a secret with a KAIROX_API_KEY key
datasources:
  datasources.yaml:
    apiVersion: 1
    datasources:
      - name: KairoX
        type: kairox-datasource
        uid: kairox
        access: proxy
        url: http://kairox.monitoring.svc:8080
        jsonData:
          authType: apiKey
          timeoutSeconds: 30
        secureJsonData:
          apiKey: $KAIROX_API_KEY
```

Then `helm upgrade --install grafana grafana/grafana -f values.yaml`.

### Grafana Cloud

Grafana Cloud only runs plugins that are signed and published in the Grafana plugin catalog, and it cannot load unsigned plugins. Until the KairoX data source is published there, use a self-managed Grafana.

Once it is in the catalog:

1. In Grafana Cloud, open **Administration → Plugins and data → Plugins**, search for **KairoX** and choose **Install**.
2. If KairoX runs in your own network (not reachable from the internet), set up [Private data source connect (PDC)](https://grafana.com/docs/grafana-cloud/connect-externally-hosted/private-data-source-connect/) and turn on **Secure Socks Proxy** in the KairoX data source settings.

## Allow the unsigned plugin

Grafana loads only signed plugins by default. Release archives are unsigned until the plugin is signed through the Grafana catalog; you can tell because the ZIP has no `MANIFEST.txt` and the release notes say "Unsigned archive". Until then, tell Grafana to load this one plugin. Skip this step for a signed archive.

Add the plugin ID to `allow_loading_unsigned_plugins` in the `[plugins]` section of the Grafana configuration:

```ini
[plugins]
allow_loading_unsigned_plugins = kairox-datasource
```

If the setting already lists other plugins, add `kairox-datasource` with a comma: `other-plugin,kairox-datasource`. Remove the `;` at the start of the line if it is commented out.

| Grafana install     | Configuration file                                                                                      |
| ------------------- | ------------------------------------------------------------------------------------------------------- |
| Linux (deb/rpm)     | `/etc/grafana/grafana.ini`                                                                              |
| Windows             | `<Grafana install folder>\conf\custom.ini` (copy `sample.ini` to `custom.ini` if it does not exist)     |
| macOS Homebrew      | `/opt/homebrew/etc/grafana/grafana.ini` (Apple Silicon) or `/usr/local/etc/grafana/grafana.ini` (Intel) |
| Docker / Kubernetes | the environment variable `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=kairox-datasource`                  |

This allows only the plugin named here, not unsigned plugins in general. Check the checksum of what you install, and download it only from the releases page.

## Restart Grafana and check the plugin

Restart Grafana so it loads the plugin:

| Grafana install | Restart command                                                                                  |
| --------------- | ------------------------------------------------------------------------------------------------ |
| Linux (systemd) | `sudo systemctl restart grafana-server`                                                          |
| Windows service | `Restart-Service Grafana` in PowerShell as Administrator, or restart **Grafana** in **Services** |
| macOS Homebrew  | `brew services restart grafana`                                                                  |
| Docker          | `docker restart grafana`                                                                         |
| Kubernetes      | `kubectl rollout restart deployment/grafana` (Helm upgrades restart it for you)                  |

Check that it loaded:

1. In Grafana, open **Administration → Plugins and data → Plugins** and search for **KairoX**. It should be listed as installed (with an "Unsigned" badge for unsigned builds).
2. Or check the Grafana log. Unsigned builds log `Running an unsigned plugin pluginID=kairox-datasource`, which is expected. A line with `kairox-datasource` and `error` points to a problem; see [Troubleshooting](#troubleshooting).

## Add the KairoX data source

### In the Grafana UI

1. Open **Connections → Data sources** and choose **Add new data source**.
2. Search for **KairoX** and select it.
3. Fill in:
   - **URL**: the KairoX server as seen from the Grafana server, for example `http://kairox:8080` or `https://kairox.example.com`. No path and no `/api/v1`.
   - **Authentication**: **None**, **API key** (paste a KairoX API key), or **Basic auth** (user name, and a password or API key).
   - Optional: **Timeout**, **Default time zone** (for example `Asia/Kolkata`, used by alerting), TLS settings (CA certificate, client certificate, skip verification).
4. Choose **Save & test**. A working setup says `Connected to KairoX <version>. N metrics are accessible with these credentials.`

All settings are described in the [README](../README.md#configure-the-data-source).

### Add the data source with provisioning

To create the data source from a file instead (Docker, Kubernetes, configuration management), put this in Grafana's provisioning folder, for example `/etc/grafana/provisioning/datasources/kairox.yaml`:

```yaml
apiVersion: 1

datasources:
  - name: KairoX
    type: kairox-datasource
    uid: kairox
    access: proxy
    url: http://kairox:8080
    jsonData:
      authType: apiKey # none | apiKey | basic
      timeoutSeconds: 30
      defaultTimeZone: Asia/Kolkata
    secureJsonData:
      apiKey: $KAIROX_API_KEY # read from Grafana's environment
```

Restart Grafana after adding or changing the file.

## Upgrade

1. Install the new version with the same method you used before:
   - **Grafana CLI:** remove the old version, then install the new one:

     ```sh
     sudo grafana cli plugins remove kairox-datasource
     sudo grafana cli --pluginUrl https://github.com/KairoX-DB/kairox-grafana-connector/releases/download/v<new version>/kairox-datasource-<new version>.zip plugins install kairox-datasource
     ```

   - **ZIP:** delete the `kairox-datasource` folder from the plugins folder and extract the new ZIP.
   - **Docker / Helm:** change the version and URL in `GF_PLUGINS_PREINSTALL_SYNC`, `GF_INSTALL_PLUGINS` or `plugins`, and recreate the container or run `helm upgrade`.
2. Restart Grafana.

Your data sources, dashboards and alert rules keep working; they are stored in Grafana, not in the plugin folder. Read the [CHANGELOG](../CHANGELOG.md) before upgrading.

## Uninstall

1. Delete the data sources that use KairoX (**Connections → Data sources**), or dashboards using them will show errors.
2. Remove the plugin: `sudo grafana cli plugins remove kairox-datasource`, or delete the `kairox-datasource` folder from the plugins folder. For Docker or Helm, remove it from the environment variable or `plugins` list.
3. Remove `kairox-datasource` from `allow_loading_unsigned_plugins`.
4. Restart Grafana.

## Troubleshooting

| What you see                                                              | What to do                                                                                                                                                                                                                     |
| ------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| KairoX is not in the data source list                                     | Check that `.../plugins/kairox-datasource/plugin.json` exists (not one folder deeper), that Grafana was restarted, and that `allow_loading_unsigned_plugins` contains `kairox-datasource`.                                     |
| Log says the plugin is unsigned and was not loaded                        | Add `kairox-datasource` to `allow_loading_unsigned_plugins` (see [Allow the unsigned plugin](#allow-the-unsigned-plugin)) and restart.                                                                                         |
| Log shows `permission denied` or `exec format error` for `gpx_kairox_...` | Run `chmod +x` on the binaries ([ZIP step 4](#from-the-zip-file-offline-or-air-gapped)). `exec format error` means the binary does not match the CPU: on a Raspberry Pi, use plugin 1.1.0 or later for 32-bit Raspberry Pi OS. |
| Log shows `failed to start plugin` with SELinux enabled                   | The plugins folder must be readable and executable for Grafana: `sudo restorecon -Rv /var/lib/grafana/plugins`.                                                                                                                |
| **Save & test**: `connection refused`, `no such host` or timeout          | The URL must be reachable from the Grafana server (from inside the container for Docker). Test with `curl http://<kairox>:8080/api/v1/version` on the Grafana server.                                                          |
| **Save & test**: HTTP 401 or 403                                          | Check the authentication type and the API key or password, and that the key has read access to metrics.                                                                                                                        |
| **Save & test**: certificate errors                                       | Add your CA certificate under TLS settings, or (for testing only) turn on **Skip TLS verify**.                                                                                                                                 |
| Panels show "KairoX returned partial data"                                | KairoX could not reach its storage and returned only recent points. Check KairoX's storage.                                                                                                                                    |

For query-level errors and their meaning, see [Troubleshooting in the README](../README.md#troubleshooting). If you are stuck, [open an issue](https://github.com/KairoX-DB/kairox-grafana-connector/issues) with your Grafana version, how you installed the plugin, and the Grafana log lines that mention `kairox-datasource`.
