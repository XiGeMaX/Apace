# Apace快速隧道

Apace is a local-first desktop and headless tunnel manager for temporary HTTP
links on macOS, Windows, and Linux. It supports Cloudflare Quick Tunnel,
localtunnel, Serveo, and localhost.run behind one persistent tunnel profile.
One local address can run all four providers simultaneously, producing up to
four independent public routes while Cloudflare remains the primary route.

The Vue interface is built for repeated operational use: create or edit a
tunnel, start and stop it, refresh the public URL, change providers, inspect
health and logs, copy the link, and generate or download a QR code locally.
Cloudflare Quick Tunnel is the default and first-priority provider.

## Features

- Vue 3 + TypeScript desktop interface embedded in a Go/Wails v3 application.
- Shared Go application service for desktop and headless REST operation.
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
  Full permission enforcement, shared Bearer authentication, and auditable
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
- Native Wails v3 prerequisites for desktop builds:
  - macOS: Xcode Command Line Tools.
  - Windows: WebView2 and the Microsoft C toolchain required by Wails.
  - Linux: GTK 3, WebKitGTK 4.1, and the distribution build dependencies
    required by Wails.

Install the Wails v3 CLI only if you plan to use its packaging commands:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

The checked-in Make targets build the application directly with `go build`.
Platform installers should be produced on their native operating system.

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
make build-headless
make build-desktop
make verify        # test + race + vet
```

Frontend material, radius, shared component, and motion conventions are documented
in [docs/UI_SYSTEM.md](docs/UI_SYSTEM.md). The visual source of truth remains
[DESIGN.md](DESIGN.md).

Runtime template behavior and the full variable catalog are documented in
[docs/RUNTIME_VARIABLES.md](docs/RUNTIME_VARIABLES.md). Webhook events,
signatures, retries, SSRF policy, testing, and replay are documented in
[docs/WEBHOOKS.md](docs/WEBHOOKS.md).

## Headless REST API and MCP

The headless process enables the REST API, listens on a loopback address by
default, and shares the same SQLite application service as the desktop build.
REST and MCP use the same HTTP listener and Bearer token.

```bash
make build-headless
./bin/apace-headless --api-listen 127.0.0.1:17890
```

Use an isolated data directory for testing:

```bash
./bin/apace-headless \
  --data-dir /tmp/apace-smoke \
  --api-listen 127.0.0.1:17890
```

The API token is resolved in this order:

1. `APACE_API_TOKEN`.
2. The file selected by `--token-file`.
3. `api-token` in the Apace data directory.

When Apace creates the token file, it uses mode `0600` on POSIX systems. The
process logs the token file path, not the token. Rotate the token from the
Settings screen or by replacing the token file while the process is stopped.
Only loopback listen addresses are accepted.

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
DATA_DIR=/tmp/apace-smoke
TOKEN=$(cat "$DATA_DIR/api-token")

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

Use the same `Authorization: Bearer <token>` header as the REST API:

```json
{
  "mcpServers": {
    "apace": {
      "url": "http://127.0.0.1:17890/mcp",
      "headers": {
        "Authorization": "Bearer <token>"
      }
    }
  }
}
```

| Permission | Data access | Allowed operations |
| --- | --- | --- |
| Basic | Tunnels, runs, and logs from the last 30 days | Read-only |
| Advanced | Tunnels, runs, and logs from the last 30 days | Read, create tunnels, start tunnels, and run tunnel health checks |
| Full | All history and configuration data | All management operations, including updates, deletion, provider core management, and backups |

Basic and Advanced access are enforced in SQLite queries and in every MCP tool
handler. Lowering the permission immediately blocks previously issued tool
calls from continuing with the old level. Selecting Full requires an explicit
risk acknowledgement in the desktop Settings screen.

Before enabling Full access, create a data backup from the confirmation
dialog. MCP clients with Full access can manage all Apace resources, so review
the connected client and its task permissions before use.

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

The data directory contains:

```text
apace.db       SQLite database
logs/          tunnel logs
cores/         managed cloudflared versions
static/        published static sites and internal manifests
api-token      generated REST API token
backups/       consistent SQLite snapshots created from Settings or MCP
```

Use `--data-dir` with the headless binary to override the default location,
or `--token-file` to place the REST token elsewhere.

## Release Checksums

Create the artifacts on each target operating system, then generate SHA-256
checksums before publishing:

macOS and Linux:

```bash
shasum -a 256 bin/apace-desktop bin/apace-headless > SHA256SUMS
shasum -a 256 -c SHA256SUMS
```

Windows PowerShell:

```powershell
Get-FileHash .\bin\apace-desktop.exe -Algorithm SHA256
Get-FileHash .\bin\apace-headless.exe -Algorithm SHA256
```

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
cmd/apace-headless/      headless REST process
internal/app/            shared application service and lifecycle
internal/api/http/       REST and MCP server, middleware, and handlers
internal/provider/       Cloudflare, localtunnel, and SSH providers
internal/store/sqlite/   schema, repository, and migrations
api/openapi.yaml         normative REST contract
frontend/src/            Vue interface, store, components, and styles
DESIGN.md                design tokens and visual-system guidance
docs/                    implementation plan and design notes
```

