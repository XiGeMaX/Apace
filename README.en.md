<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/logo/exports/identity/apace-lockup-horizontal-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="brand/logo/exports/identity/apace-lockup-horizontal-color.png" />
    <img src="brand/logo/exports/identity/apace-lockup-horizontal-color.png" alt="Apace" width="360" />
  </picture>
  <p>Expose local HTTP services through temporary public URLs and verify whether they are actually reachable.</p>
  <p>
    <a href="https://github.com/xigemax/apace/releases"><img src="https://img.shields.io/github/v/release/xigemax/apace?display_name=tag&sort=semver&style=flat-square" alt="GitHub Release" /></a>
    <a href="https://github.com/xigemax/apace/pkgs/container/apace"><img src="https://img.shields.io/badge/GHCR-ghcr.io%2Fxigemax%2Fapace-2496ED?logo=docker&logoColor=white&style=flat-square" alt="GHCR Image" /></a>
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white&style=flat-square" alt="Go 1.26" />
    <img src="https://img.shields.io/badge/MCP-Streamable%20HTTP-314C45?style=flat-square" alt="MCP Streamable HTTP" />
    <img src="https://img.shields.io/badge/license-GPL--3.0--only-blue?style=flat-square" alt="GPL-3.0-only" />
  </p>
  <p>
    <a href="README.md">简体中文</a> · <strong>English</strong>
  </p>
  <p>
    <a href="#quick-start">Quick start</a> ·
    <a href="#features">Features</a> ·
    <a href="#ui">UI</a> ·
    <a href="#rest-api-and-mcp">REST API and MCP</a> ·
    <a href="#data-and-backups">Data</a> ·
    <a href="#development">Development</a>
  </p>
</div>

![Tunnels](docs/screenshots/tunnels.png)

## Features

- **Parallel providers**: One tunnel profile can enable Cloudflare Quick Tunnel, localtunnel, Serveo, localhost.run, and srv.us at the same time. Each route gets its own public URL, run state, health score, and QR code.
- **Local + public health checks**: Session alive 30, local target 25, public endpoint 35, public latency ≤ 800 ms 10. `HEALTHY` 85–100, `USABLE` 60–84, `DEGRADED` 0–59. Three consecutive public failures move a route to `DEGRADED`.
- **Persistent profiles**: Name, local URL, provider set, health path, and interval are stored in local SQLite; public URLs can be replaced at any time.
- **Static HTML publishing**: Upload files or a folder to serve an isolated loopback site; limits are 500 files, 20 MiB per file, and 100 MiB total.
- **Automation interfaces**: Versioned REST API (OpenAPI 3.1) and Streamable HTTP MCP, disabled by default and bound to loopback only.
- **Webhooks and variable templates**: `tunnel.log.created`, `tunnel.state.changed`, `tunnel.health.changed`, `tunnel.url.changed`, `tunnel.run.ended`; HMAC-SHA256 signatures, exponential backoff retries, SSRF protection.

| Provider | Core | Public domains |
| --- | --- | --- |
| Cloudflare Quick Tunnel | Managed `cloudflared` / local binary | `*.trycloudflare.com` |
| localtunnel | Built-in Go client | `*.loca.lt`, `*.localtunnel.me` |
| Serveo | Built-in SSH client | `*.serveo.net`, `*.serveousercontent.com` |
| localhost.run | Built-in SSH client | `*.localhost.run`, `*.lhr.life` |
| srv.us | Built-in SSH client | `*.srv.us` |

Temporary tunnels have no SLA; when a link fails, rely on health status and run logs.

## UI

### Providers

![Providers](docs/screenshots/providers.png)

### Run logs

![Run logs](docs/screenshots/logs.png)

### Settings · Local interfaces

![Settings](docs/screenshots/settings.png)

## Quick start

### Docker

Create `compose.yaml`:

```yaml
services:
  apace:
    container_name: apace
    image: ghcr.io/xigemax/apace:latest
    user: "10001:10001"
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TZ: Asia/Shanghai
    volumes:
      - apace-data:/data

volumes:
  apace-data:
    name: apace-data
```

```bash
docker compose up -d
```

Open `http://127.0.0.1:8080/`; from other devices on the LAN use `http://<host-ip>:8080/`.

> [!WARNING]
> The web console has no login. It is exposed to the LAN by default, so use it only on trusted networks; put it behind an authenticating reverse proxy before exposing it to the internet.

### Headless client

For servers, NAS devices, or hosts without a desktop environment. Download `apace-web_<version>_<os>_<arch>.tar.gz` from [Releases](https://github.com/xigemax/apace/releases) and run it after extracting. It opens no native window; use the full interface, REST API, and MCP from a browser.

```bash
mkdir -p ~/apace
tar -xzf apace-web_<version>_linux_amd64.tar.gz -C ~/apace
~/apace/apace-web
```

It listens on `127.0.0.1:8080` by default; open `http://127.0.0.1:8080/`. On Windows run `apace-web.exe`; on macOS and Linux run `apace-web`. The program refuses to run as root; use a regular user.

On Linux you can run it as a systemd service. Create a dedicated user and install the binary:

```bash
sudo useradd --system --user-group --home-dir /var/lib/apace --create-home --shell /usr/sbin/nologin apace
sudo install -m 0755 ~/apace/apace-web /usr/local/bin/apace-web
sudo install -d -m 0700 -o apace -g apace /var/lib/apace
```

Write `/etc/systemd/system/apace.service`:

```ini
[Unit]
Description=Apace headless client
After=network-online.target
Wants=network-online.target

[Service]
User=apace
Group=apace
Environment=APACE_DATA_DIR=/var/lib/apace
Environment=APACE_WEB_LISTEN=127.0.0.1:8080
ExecStart=/usr/local/bin/apace-web
Restart=on-failure
RestartSec=2
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/apace

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now apace
sudo systemctl status apace
```

Data is stored in `/var/lib/apace`. For access from other devices, restrict sources with a firewall and place the service behind an authenticating reverse proxy.

### Desktop

Download from [Releases](https://github.com/xigemax/apace/releases): Windows `.exe`, macOS `.dmg`, Linux `.deb` / `.rpm` / `.AppImage`, and fnOS `.fpk`. Checksums are listed in `SHA256SUMS`. macOS builds are not notarized by Apple.

### Run from source

```bash
make install
make frontend
go run ./cmd/apace-web     # http://127.0.0.1:8080/
make build-web             # ./bin/apace-web
make build-desktop         # ./bin/apace-desktop
```

Requires Go 1.26+, Node.js 24.11+, and pnpm 11.25+.

## REST API and MCP

Disabled by default, with no TCP listen address configured. Fill in a loopback address under **Settings → Local interfaces** and save to enable them; both share that listener (`127.0.0.1:17890` is offered as the restore value) and use separate bearer tokens.

| Endpoint | URL | Auth |
| --- | --- | --- |
| REST API | `http://127.0.0.1:17890/api/v1` | `Authorization: Bearer <rest-token>` |
| MCP | `http://127.0.0.1:17890/mcp` | `Authorization: Bearer <mcp-token>` |
| Metadata | `/api/v1/health`, `/api/v1/openapi.json`, `/api/v1/docs` | None |

Docker proxies both through the web port: `http://127.0.0.1:8080/api/v1` and `http://127.0.0.1:8080/mcp`.

```bash
curl -sS http://127.0.0.1:17890/api/v1/health
curl -sS -H "Authorization: Bearer $APACE_API_TOKEN" http://127.0.0.1:17890/api/v1/tunnels
```

MCP client configuration (use port `8080` for Docker):

```json
{
  "mcpServers": {
    "apace": {
      "url": "http://127.0.0.1:17890/mcp",
      "headers": { "Authorization": "Bearer <mcp-token>" }
    }
  }
}
```

MCP permissions: `Basic` can read the last 30 days of data and the current provider configuration; `Advanced` can create or start tunnels and run health checks; `Full` can manage all data and configuration and requires risk confirmation before enabling. Full contract: [api/openapi.yaml](api/openapi.yaml).

## Data and backups

| Platform | Default data directory |
| --- | --- |
| macOS | `~/Library/Application Support/Apace/` |
| Windows | `%APPDATA%\Apace\` |
| Linux | `${XDG_DATA_HOME:-$HOME/.local/share}/Apace/` |
| Docker | `/data` (named volume `apace-data`) |

```text
apace.db       SQLite database
logs/          tunnel run logs
cores/         managed cloudflared versions
static/        published static sites
api-token      REST API token
mcp-token      MCP token
webhook.key    Webhook signing material
backups/       consistent SQLite backups
```

| Environment variable | Purpose |
| --- | --- |
| `APACE_DATA_DIR` | Override the data directory |
| `APACE_WEB_LISTEN` | Web listen address, default `127.0.0.1:8080` |
| `APACE_API_TOKEN` / `APACE_MCP_TOKEN` | Set tokens directly, taking precedence over the token files |

In-app **Backup data** creates a consistent SQLite snapshot; database backups exclude logs, provider cores, static sites, and token files.

## Development

| Command | Purpose |
| --- | --- |
| `make test` | Build the frontend, run Go tests and frontend static checks |
| `make dev` | Frontend dev server proxying to local Apace |
| `make build-web` | Build the headless client at `bin/apace-web` |
| `make build-desktop` | Build `bin/apace-desktop` |
| `make package-release` | Build release artifacts and checksums for the current platform |
| `make docker-build` | Build the container image |
| `make openapi` | Validate OpenAPI with Redocly |
| `make check-isolation` | Check platform and fnOS source isolation |

## Documentation

- [REST API contract](api/openapi.yaml)
- [Webhook delivery specification](docs/WEBHOOKS.md)
- [Runtime variables specification](docs/RUNTIME_VARIABLES.md)
- [fnOS packaging and isolation design](docs/fnos.md)
- [Cross-platform isolation and compatibility](docs/cross-platform-isolation.md)
- [Design system](DESIGN.md) · [UI component and interaction spec](docs/UI_SYSTEM.md)

Apace is released under GPL-3.0-only. See [LICENSE](LICENSE).
