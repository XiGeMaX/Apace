<div align="center">
  <img src="brand/logo/exports/app-icons/apace-256.png" alt="Apace" width="88" height="88" />
  <h1>Apace 快速隧道</h1>
  <p>把本机 HTTP 服务变成临时公网链接，并确认链接当前是否可用。</p>
  <p>
    <a href="https://github.com/xigemax/apace/releases"><img src="https://img.shields.io/github/v/release/xigemax/apace?display_name=tag&sort=semver&style=flat-square" alt="GitHub Release" /></a>
    <a href="https://github.com/xigemax/apace/pkgs/container/apace"><img src="https://img.shields.io/badge/GHCR-ghcr.io%2Fxigemax%2Fapace-2496ED?logo=docker&logoColor=white&style=flat-square" alt="GHCR Image" /></a>
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white&style=flat-square" alt="Go 1.26" />
    <img src="https://img.shields.io/badge/MCP-Streamable%20HTTP-314C45?style=flat-square" alt="MCP Streamable HTTP" />
    <img src="https://img.shields.io/badge/license-GPL--3.0--only-blue?style=flat-square" alt="GPL-3.0-only" />
  </p>
  <p>
    <a href="#快速开始">快速开始</a> ·
    <a href="#功能">功能</a> ·
    <a href="#界面">界面</a> ·
    <a href="#rest-api-与-mcp">REST API 与 MCP</a> ·
    <a href="#数据与备份">数据</a> ·
    <a href="#开发">开发</a>
  </p>
</div>

![隧道](docs/screenshots/tunnels.png)

## 功能

- **多服务商并行**：一条隧道配置可同时启用 Cloudflare Quick Tunnel、localtunnel、Serveo、localhost.run；每条路由有独立的公网地址、运行状态、健康分数和二维码。
- **本地 + 公网健康检查**：会话存活 30 分、本地目标 25 分、公网入口 35 分、公网延迟 ≤ 800 ms 10 分。`HEALTHY` 85–100，`USABLE` 60–84，`DEGRADED` 0–59；公网连续失败 3 次进入 `DEGRADED`。
- **配置持久化**：名称、本地地址、服务商集合、健康检查路径与间隔保存在本地 SQLite，公网链接可以随时替换。
- **静态 HTML 发布**：上传文件或文件夹生成独立 loopback 站点，上限 500 个文件、单文件 20 MiB、总计 100 MiB。
- **自动化接口**：版本化 REST API（OpenAPI 3.1）与 Streamable HTTP MCP，默认关闭，仅监听回环地址。
- **Webhook 与变量模板**：`tunnel.log.created`、`tunnel.state.changed`、`tunnel.health.changed`、`tunnel.url.changed`、`tunnel.run.ended`；HMAC-SHA256 签名、指数退避重试、SSRF 防护。

| 服务商 | 核心 | 公网域名 |
| --- | --- | --- |
| Cloudflare Quick Tunnel | 托管 `cloudflared` / 本地文件 | `*.trycloudflare.com` |
| localtunnel | 内置 Go 客户端 | `*.loca.lt`、`*.localtunnel.me` |
| Serveo | 内置 SSH 客户端 | `*.serveo.net`、`*.serveousercontent.com` |
| localhost.run | 内置 SSH 客户端 | `*.localhost.run`、`*.lhr.life` |

临时隧道没有 SLA；链接失效时以健康状态和运行日志为准。

## 界面

### 服务商

![服务商](docs/screenshots/providers.png)

### 运行日志

![运行日志](docs/screenshots/logs.png)

### 设置 · 本机接口

![设置](docs/screenshots/settings.png)

### 二维码

<p align="center"><img src="docs/screenshots/qr.png" alt="二维码" width="460" /></p>

## 快速开始

### Docker

新建 `compose.yaml`：

```yaml
name: apace

services:
  apace:
    container_name: apace
    image: ghcr.io/xigemax/apace:latest
    user: "10001:10001"
    init: true
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"
    environment:
      APACE_DATA_DIR: /data
      APACE_WEB_LISTEN: 0.0.0.0:8080
      TZ: Asia/Shanghai
    volumes:
      - apace-data:/data
    extra_hosts:
      - "host.docker.internal:host-gateway"
    read_only: true
    tmpfs:
      - /tmp:size=64m,mode=1777
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
    stop_grace_period: 15s
    healthcheck:
      test: ["CMD", "curl", "--fail", "--silent", "--show-error", "http://127.0.0.1:8080/healthz"]
      interval: 30s
      timeout: 5s
      start_period: 10s
      retries: 5

volumes:
  apace-data:
```

```bash
docker compose up -d
```

打开 `http://127.0.0.1:8080/`。容器内访问宿主机服务使用 `http://host.docker.internal:<端口>`。

> [!WARNING]
> Web 控制台没有登录。示例仅绑定 `127.0.0.1`；需要局域网或公网访问时，放到防火墙或认证反向代理之后。

### 无头客户端

适合服务器、NAS 或没有桌面环境的主机。从 [Releases](https://github.com/xigemax/apace/releases) 下载 `apace-web_<version>_<os>_<arch>.tar.gz`，解压后直接运行；它不打开原生窗口，启动后通过浏览器使用完整界面、REST API 与 MCP。

```bash
mkdir -p ~/apace
tar -xzf apace-web_<version>_linux_amd64.tar.gz -C ~/apace
~/apace/apace-web
```

默认监听 `127.0.0.1:8080`，打开 `http://127.0.0.1:8080/` 即可使用。Windows 运行 `apace-web.exe`；macOS 与 Linux 直接运行 `apace-web`。程序拒绝以 root 启动，请使用普通用户运行。

Linux 可用 systemd 常驻部署。先创建专用用户并安装二进制：

```bash
sudo useradd --system --user-group --home-dir /var/lib/apace --create-home --shell /usr/sbin/nologin apace
sudo install -m 0755 ~/apace/apace-web /usr/local/bin/apace-web
sudo install -d -m 0700 -o apace -g apace /var/lib/apace
```

写入 `/etc/systemd/system/apace.service`：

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

数据保存在 `/var/lib/apace`。如需从其他设备访问，仍应先通过防火墙限制来源，并置于带认证的反向代理之后。

### 桌面版

从 [Releases](https://github.com/xigemax/apace/releases) 下载对应平台：Windows `.exe`、macOS `.dmg`、Linux `.deb` / `.rpm` / `.AppImage`、飞牛 fnOS `.fpk`，校验和见 `SHA256SUMS`。macOS 构建未经 Apple 公证。

### 从源码运行

```bash
make install
make frontend
go run ./cmd/apace-web     # http://127.0.0.1:8080/
make build-web             # ./bin/apace-web
make build-desktop         # ./bin/apace-desktop
```

依赖 Go 1.26+、Node.js 24.11+、pnpm 11.25+。

## REST API 与 MCP

默认停用。在 **设置 → 本机接口** 开启后，两者共用回环监听 `127.0.0.1:17890`，使用独立的 Bearer Token。

| 入口 | 地址 | 鉴权 |
| --- | --- | --- |
| REST API | `http://127.0.0.1:17890/api/v1` | `Authorization: Bearer <rest-token>` |
| MCP | `http://127.0.0.1:17890/mcp` | `Authorization: Bearer <mcp-token>` |
| 元数据 | `/api/v1/health`、`/api/v1/openapi.json`、`/api/v1/docs` | 无 |

Docker 版通过 Web 端口代理：`http://127.0.0.1:8080/api/v1`、`http://127.0.0.1:8080/mcp`。

```bash
curl -sS http://127.0.0.1:17890/api/v1/health
curl -sS -H "Authorization: Bearer $APACE_API_TOKEN" http://127.0.0.1:17890/api/v1/tunnels
```

MCP 客户端配置（Docker 版把端口改为 `8080`）：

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

MCP 权限：`基础` 只读最近 30 天数据与当前服务商配置；`高级` 可创建/启动隧道和执行健康检查；`完全` 可管理全部数据与配置，启用前需确认风险。完整契约见 [api/openapi.yaml](api/openapi.yaml)。

## 数据与备份

| 平台 | 默认数据目录 |
| --- | --- |
| macOS | `~/Library/Application Support/Apace/` |
| Windows | `%APPDATA%\Apace\` |
| Linux | `${XDG_DATA_HOME:-$HOME/.local/share}/Apace/` |
| Docker | `/data`（命名卷 `apace-data`） |

```text
apace.db       SQLite 数据库
logs/          隧道运行日志
cores/         托管 cloudflared 版本
static/        已发布静态站点
api-token      REST API Token
mcp-token      MCP Token
webhook.key    Webhook 密钥材料
backups/       数据库一致性备份
```

| 环境变量 | 作用 |
| --- | --- |
| `APACE_DATA_DIR` | 覆盖数据目录 |
| `APACE_WEB_LISTEN` | Web 监听地址，默认 `127.0.0.1:8080` |
| `APACE_API_TOKEN` / `APACE_MCP_TOKEN` | 指定 Token，优先于数据目录中的 Token 文件 |

应用内 **备份数据** 生成 SQLite 一致性快照；数据库备份不包含日志、Provider 核心、静态站点和 Token 文件。

## 开发

| 命令 | 作用 |
| --- | --- |
| `make test` | 构建前端，运行 Go 测试和前端静态检查 |
| `make dev` | 前端开发服务器，代理到本地 Apace |
| `make build-web` | 生成无头客户端 `bin/apace-web` |
| `make build-desktop` | 生成 `bin/apace-desktop` |
| `make package-release` | 生成当前平台发布包与校验和 |
| `make docker-build` | 构建容器镜像 |
| `make openapi` | Redocly 校验 OpenAPI |
| `make check-isolation` | 校验各平台与 fnOS 源文件隔离 |

## 文档

- [REST API 契约](api/openapi.yaml)
- [Webhook 投递规范](docs/WEBHOOKS.md)
- [运行时变量规范](docs/RUNTIME_VARIABLES.md)
- [飞牛 fnOS 打包与隔离设计](docs/fnos.md)
- [跨平台功能隔离与兼容标准](docs/cross-platform-isolation.md)
- [视觉系统](DESIGN.md) · [UI 组件与交互规范](docs/UI_SYSTEM.md)

Apace 以 GPL-3.0-only 发布，见 [LICENSE](LICENSE)。
