# Apace快速隧道

Apace is a local-first desktop tunnel manager for temporary HTTP links on
macOS, Windows, and Linux. It supports Cloudflare Quick Tunnel,
localtunnel, Serveo, and localhost.run behind one persistent tunnel profile.
One local address can run all four providers simultaneously, producing up to
four independent public routes while Cloudflare remains the primary route.

The Vue interface is built for repeated operational use: create or edit a
tunnel, start and stop it, refresh the public URL, change providers, inspect
health and logs, copy the link, and generate or download a QR code locally.
Cloudflare Quick Tunnel is the default and first-priority provider.

## Features

- Vue 3 + TypeScript desktop interface embedded in a Go/Wails v3 application.
- Embedded Go HTTP service for optional local REST and MCP integrations.
- SQLite persistence for tunnel profiles, provider configuration, runs, logs,
  API/MCP/Webhook settings, webhook subscriptions and deliveries, operations,
  and idempotency records.
- Cloudflare Quick Tunnel with managed `cloudflared` install, update, external
  file selection, and rollback.
- Built-in Go clients for localtunnel, Serveo, and localhost.run.
- Concurrent multi-provider routes for one local target, with independent URLs,
  run states, health checks, copy actions, and QR codes for each provider.
- HTML static hosting from a selected file set or folder. Files are uploaded by
  button or drag and drop, published to an internal loopback web server, and
  exposed through the same four-provider route model. Each site receives its own
  loopback port so TCP-based providers can forward the site without relying on a
  shared path prefix.
- Local and public health checks with a health score, latency, last-check time,
  and a `DEGRADED` state after three consecutive public failures.
- Versioned `/api/v1` REST API with Bearer-token authentication, OpenAPI 3.1,
  cursor pagination, optimistic versions, and idempotent writes.
- Streamable HTTP MCP endpoint at `/mcp` with server-side Basic, Advanced, and
  Full permission enforcement, an independent Bearer token, and auditable
  recent-data limits.
- Runtime variable registry with `{variable}` templates for system, service,
  tunnel, health, and event values, including context-aware JSON, URL, Header,
  and script-argument encoding.
- Per-tunnel webhooks for log, state, URL, health, and run-ended events, with
  event filters, frozen retry snapshots, HMAC signatures, delivery history,
  manual replay, and SSRF protection.
- Explicit support for unsigned Windows builds and unsigned, non-notarized
  macOS builds.

## Requirements

- Go 1.26 or newer.
- Node.js 20 or newer and pnpm 10 or newer.
- Docker 20.10 or newer with Docker Compose v2 for the containerized web app.
- Native Wails v3 prerequisites for desktop builds:
  - macOS: Xcode Command Line Tools.
  - Windows: WebView2 and the Microsoft C toolchain required by Wails.
  - Linux: GTK 4, WebKitGTK 6.0, and the distribution build dependencies
    required by Wails.

Install the Wails v3 CLI only if you plan to use its packaging commands:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

The checked-in Make targets build the application directly with `go build`.
Platform installers should be produced on their native operating system.

## Docker

The container build uses the browser UI rather than the native Wails window. It
contains the real Go service, embedded Vue assets, SQLite persistence, tunnel
providers, REST API, and MCP endpoint. No host-level Go, Node.js, database, or
cloudflared install is required.

Start the complete application:

```bash
cp .env.example .env
docker compose up --build -d
```

Open `http://127.0.0.1:8080/`. The Compose file publishes the port to host
loopback by default and stores application data in the `apace-data` named
volume.

Useful container commands:

```bash
make docker-up       # build and start in the background
make docker-logs     # follow application logs
make docker-verify   # validate the Compose configuration
make docker-down     # stop and remove the container, retaining data
```

Public npm packages need no registry credentials. For a private registry, keep
credentials outside the build context and pass the config as a BuildKit secret:

```bash
NPMRC_PATH="$HOME/.npmrc" \
  docker compose -f compose.yaml -f compose.npm.yaml up --build -d
```

REST and MCP remain disabled until enabled under Settings. When enabled in the
containerized app, use the same public origin:

```text
http://127.0.0.1:8080/api/v1
http://127.0.0.1:8080/mcp
```

The web server proxies those paths to the loopback-only internal listeners, so
only port `8080` needs to be published. Keep the Compose port bound to
`127.0.0.1` unless an authenticated reverse proxy protects the UI.

The browser UI is intentionally available only on loopback in the supplied
Compose stack. Tunnel targets running on the host should use
`http://host.docker.internal:<port>` from inside the container. Services bound
strictly to the host's `127.0.0.1` interface may need to listen on an interface
reachable from Docker.

Application data paths inside the container are rooted at `APACE_DATA_DIR`
(`/data` in the image). To back up the complete volume:

```bash
docker run --rm -v apace_apace-data:/data -v "$PWD":/backup \
  alpine:3.22 tar czf /backup/apace-data.tar.gz -C /data .
```

## Development

```bash
pnpm --dir frontend install
make frontend
make test
make build-desktop
```

Run the desktop application:

```bash
./bin/apace-desktop
```

`make dev` starts only the Vite interface at `http://127.0.0.1:5173/`. The
browser preview uses explicit demo data because Wails bindings are unavailable
outside the desktop runtime.

Useful commands:

```bash
make test          # frontend build, Go tests, Vitest
make test-race     # Go race detector
make vet           # go vet
make openapi       # Redocly lint for api/openapi.yaml
make build-desktop
make verify        # test + race + vet
make docker-up     # build and run the browser app in Docker
```

Frontend material, radius, shared component, and motion conventions are documented
in [docs/UI_SYSTEM.md](docs/UI_SYSTEM.md). The visual source of truth remains
[DESIGN.md](DESIGN.md).

Runtime template behavior and the full variable catalog are documented in
[docs/RUNTIME_VARIABLES.md](docs/RUNTIME_VARIABLES.md). Webhook events,
signatures, retries, SSRF policy, testing, and replay are documented in
[docs/WEBHOOKS.md](docs/WEBHOOKS.md).

## Local REST API and MCP

Open the desktop app, go to Settings, and enable REST API or MCP. The embedded
HTTP service listens on a loopback address and uses the same SQLite application
service as the desktop interface. REST and MCP use the same listener but
separate Bearer tokens.

The active address is shown in Settings. REST and MCP remain disabled until
enabled there, and both accept only loopback listen addresses.

REST and MCP tokens are resolved independently:

| Protocol | Environment override | Default file |
| --- | --- | --- |
| REST | `APACE_API_TOKEN` | `api-token` |
| MCP | `APACE_MCP_TOKEN` | `mcp-token` |

When Apace creates either token file, it uses mode `0600` on POSIX systems. The
app never writes token values to logs. Rotate either token independently from
Settings.

Public endpoints:

```text
GET /api/v1/health
GET /api/v1/openapi.json
GET /api/v1/docs
```

Other endpoints require:

```http
Authorization: Bearer <token>
```

Example:

```bash
TOKEN="<rest-token-from-settings>"

curl -sS http://127.0.0.1:17890/api/v1/health
curl -sS \
  -H "Authorization: Bearer $TOKEN" \
  http://127.0.0.1:17890/api/v1/providers
curl -sS \
  -H "Authorization: Bearer $TOKEN" \
  http://127.0.0.1:17890/api/v1/tunnels
```

Create one profile with all four providers:

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/tunnels \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: create-four-route-preview" \
  --data '{
    "name": "四路预览",
    "localUrl": "http://127.0.0.1:5173",
    "providerId": "cloudflare",
    "providerIds": ["serveo", "localhost.run", "cloudflare", "localtunnel"],
    "autoStart": false,
    "healthPath": "/",
    "healthIntervalSeconds": 30
  }'
```

The API returns `providerIds` in Cloudflare-first canonical order and
`providerRuns` as the latest independent run for each configured provider.
Existing clients can continue sending only `providerId`.

### MCP access

Enable MCP in Settings and select a permission level. The endpoint uses
Streamable HTTP with JSON responses:

```text
http://127.0.0.1:17890/mcp
```

Use the MCP token, not the REST token:

```json
{
  "mcpServers": {
    "apace": {
      "url": "http://127.0.0.1:17890/mcp",
      "headers": {
        "Authorization": "Bearer <mcp-token>"
      }
    }
  }
}
```

| Permission | Data access | Allowed operations |
| --- | --- | --- |
| Basic | Tunnels, runs, logs, and webhooks from the last 30 days; current provider configuration | Read-only |
| Advanced | Tunnels, runs, logs, and webhooks from the last 30 days; current provider configuration | Read, create tunnels, start tunnels without replacing active runs, and run tunnel health checks |
| Full | All history and configuration data | All resource management exposed by MCP, including tunnels, providers, static sites, webhooks, delivery settings, runtime variables, provider cores, and backups |

Basic and Advanced access are enforced in SQLite queries and in every MCP tool
handler. Lowering the permission immediately blocks previously issued tool
calls from continuing with the old level. Selecting Full requires an explicit
risk acknowledgement in the desktop Settings screen. The MCP token is rejected
by `/api/v1`, and the REST token is rejected by `/mcp`.

Before enabling Full access, create a data backup from the confirmation
dialog. MCP clients with Full access can manage all resource data and
resource-management tools exposed by MCP. API/MCP enablement, MCP permissions,
and REST/MCP token rotation remain desktop-only settings. Review the connected
client and its task permissions before use.

### Static HTML tunnels

First publish a static site with multipart form data. The optional `paths`
fields map to `files` by index and preserve nested relative paths:

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/static-sites \
  -H "Authorization: Bearer $TOKEN" \
  -F "files=@./dist/index.html" \
  -F "files=@./dist/assets/app.css" \
  -F "paths=index.html" \
  -F "paths=assets/app.css"
```

Then create a static tunnel from the returned site ID:

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/tunnels \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: publish-static-preview" \
  --data '{
    "name": "静态预览",
    "sourceType": "STATIC",
    "staticSiteId": "019ab8c6-5e20-7a61-9db4-0ac5ba6d0a58",
    "providerId": "cloudflare",
    "providerIds": ["cloudflare", "localtunnel", "serveo", "localhost.run"],
    "autoStart": false,
    "healthPath": "/",
    "healthIntervalSeconds": 30
  }'
```

Static sites allow up to 500 files, 20 MiB per file, and 100 MiB total. Apace
selects `index.html` first, then the shallowest HTML file as the entry point.
Multipart uploads are intentionally not treated as replay-safe operations.

The full contract is [api/openapi.yaml](api/openapi.yaml). Resource mutations
support `Idempotency-Key`; tunnel and provider updates use the returned
`version` for optimistic concurrency.

## Data Locations

- macOS: `~/Library/Application Support/Apace/`
- Windows: `%APPDATA%\Apace\`
- Linux: `${XDG_DATA_HOME:-$HOME/.local/share}/Apace/`

Set `APACE_DATA_DIR` to override this location for standalone or container
deployments.

The data directory contains:

```text
apace.db       SQLite database
logs/          tunnel logs
cores/         managed cloudflared versions
static/        published static sites and internal manifests
api-token      generated REST API token
mcp-token      generated MCP token with the configured permission level
backups/       consistent SQLite snapshots created from Settings or MCP
```

The desktop app keeps the database, tokens, logs, provider cores, and published
static sites in this directory.

## Versioning and Releases

The current application version is `0.5.5`. The root `VERSION` file is the
release source of truth; the Go defaults, OpenAPI document, frontend package,
Dockerfile defaults, Compose file, and environment example are checked against
it by `go test ./internal/version`.

Build a complete local release set with:

```bash
make package-release
```

This produces macOS `.app` bundles for Intel and Apple Silicon, Windows GUI
executables for amd64 and arm64, Linux amd64 and arm64 binaries, browser-server
binaries for the same targets, and `dist/release/SHA256SUMS`.

Pushing a `v*` tag runs `.github/workflows/release.yml` and publishes those
archives plus checksums to GitHub Releases. The tag must match `VERSION`:

```bash
git tag v0.5.5
git push origin v0.5.5
```

`.github/workflows/docker.yml` builds multi-architecture images for
`linux/amd64` and `linux/arm64`. Version tags publish to:

```text
ghcr.io/xigemax/apace:0.5.5
xigemax/apace:0.5.5
```

Configure the repository secrets `DOCKERHUB_USERNAME` and
`DOCKERHUB_TOKEN` before pushing a release tag. Set the repository variable
`DOCKERHUB_NAMESPACE` if the Docker Hub account name differs from the default
`xigemax`. Branch builds publish `main` and commit-SHA tags; pull requests
build the image without pushing it.

## Unsigned Builds

Release artifacts are intentionally unsigned and macOS artifacts are not
notarized. This is a supported distribution choice for this project, not a
claim that operating-system security prompts are absent.

- macOS Gatekeeper may block the first launch. Users can verify the SHA-256
  checksum, then approve the application in System Settings > Privacy &
  Security or through Finder's contextual Open action.
- Windows SmartScreen may show an unknown-publisher warning. Users can verify
  the SHA-256 checksum and choose More info > Run anyway.
- Linux package signatures depend on the eventual distribution channel. The
  checksum file remains the minimum integrity artifact.

Publish the checksum file next to the release artifacts and never instruct
users to disable Gatekeeper, SmartScreen, antivirus, or system integrity
protection globally.

## Project Layout

```text
cmd/apace-desktop/       Wails v3 desktop entry point
cmd/apace-web/           browser entry point used by Docker
internal/app/            shared application service and lifecycle
internal/api/http/       REST and MCP server, middleware, and handlers
internal/provider/       Cloudflare, localtunnel, and SSH providers
internal/store/sqlite/   schema, repository, and migrations
api/openapi.yaml         normative REST contract
frontend/src/            Vue interface, store, components, and styles
DESIGN.md                design tokens and visual-system guidance
docs/                    implementation plan and design notes
```

