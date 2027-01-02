<div align="center">
  <img src="brand/logo/exports/app-icons/apace-256.png" alt="Apace" width="88" height="88" />
  <h1>Apace 快速隧道</h1>
  <p><strong>把本机服务变成多条可观测的临时公网链接。</strong></p>
  <p>一个持久化隧道配置，同时管理 Cloudflare Quick Tunnel、localtunnel、Serveo 和 localhost.run。</p>
  <p>
    <a href="https://github.com/xigemax/apace/releases"><img src="https://img.shields.io/github/v/release/xigemax/apace?display_name=tag&sort=semver&style=flat-square" alt="GitHub Release" /></a>
    <a href="https://github.com/xigemax/apace/pkgs/container/apace"><img src="https://img.shields.io/badge/GHCR-ghcr.io%2Fxigemax%2Fapace-2496ED?logo=docker&logoColor=white&style=flat-square" alt="GHCR Image" /></a>
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white&style=flat-square" alt="Go 1.26" />
    <img src="https://img.shields.io/badge/frontend--kit-2.0-2367C9?style=flat-square" alt="frontend-kit 2.0" />
    <img src="https://img.shields.io/badge/MCP-Streamable%20HTTP-314C45?style=flat-square" alt="MCP Streamable HTTP" />
  </p>
  <p>
    <a href="#快速开始">快速开始</a> ·
    <a href="#核心能力">核心能力</a> ·
    <a href="#rest-api-与-mcp">REST API 与 MCP</a> ·
    <a href="#数据备份与恢复">数据与备份</a> ·
    <a href="#开发与构建">开发</a>
  </p>
</div>

> [!NOTE]
> Apace 面向开发者和本机运维场景。Cloudflare Quick Tunnel、localtunnel、Serveo 和 localhost.run 都提供临时链接，不承诺 SLA；链接失效时应检查服务商状态和运行日志，Apace 不会仅因为进程还活着就把链路标记为健康。

## 为什么使用 Apace

本地开发时，给同事演示页面、接第三方回调、临时调试移动端或验证 Webhook，通常都要重新寻找隧道命令、复制不断变化的公网地址，并判断链接是真的可访问还是只启动了一个进程。

Apace 把这些重复操作集中在一个界面中：

- **一个配置对应多个公网入口**：同一个本地目标可以同时运行四个服务商，每个服务商拥有独立的链接、运行状态、健康分数和二维码。
- **配置持久化，链接随时替换**：名称、本地地址、健康检查路径、检查间隔和服务商集合保存在本地 SQLite 中。
- **健康判断覆盖整条链路**：同时检查本地目标和公网入口，区分“进程在线”和“公网真的可用”。
- **数据默认留在本机**：隧道、运行记录、日志、Token、静态站点和 Webhook 密钥均保存在本地数据目录。
- **桌面与浏览器两种入口**：原生 Wails 桌面应用，或通过 Docker 运行自带 UI、REST API 和 MCP 的浏览器版本。
- **可为自动化提供接口**：版本化 REST API、Streamable HTTP MCP、Webhook 投递和运行时变量模板共用同一套应用服务。

## 快速开始

### 单文件 Docker Compose 部署

无需克隆仓库或安装 Go、Node.js、SQLite，也无需在宿主机单独安装 `cloudflared`。新建 `compose.yaml`，粘贴以下内容：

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

启动并查看日志：

```bash
docker compose up -d
docker compose logs -f apace
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 即可使用。停止容器但保留数据：

```bash
docker compose down
```

升级镜像：

```bash
docker compose pull
docker compose up -d
```

镜像与示例都固定以非 root 的 `10001:10001` 运行，使用只读根文件系统、移除全部 capabilities，并以命名卷 `apace-data` 保存数据；不要把 `user` 改为 `root` 或 `"0:0"`。如果自行改成绑定挂载，先由宿主管理员把目录所有者设为 `10001:10001`：

```bash
mkdir -p data
chown -R 10001:10001 data
```

> [!CAUTION]
> Web 控制台本身没有登录页。默认只监听 `127.0.0.1:8080`。需要从局域网访问时改为 `"8080:8080"`，并确保由受信任网络、防火墙或带认证的反向代理保护。

### 容器访问宿主机服务

容器内的 `127.0.0.1` 指向 Apace 容器自身，不是宿主机。宿主机端口为 `3000` 时，在 Apace 中填写：

```text
http://host.docker.internal:3000
```

Compose 示例中的 `extra_hosts` 同时兼容 Linux；Docker Desktop 通常已经内置这个主机名。若宿主机服务只监听 `127.0.0.1`，需要让它监听容器可访问的接口，或通过宿主机反向代理暴露。

### 从源码构建容器

仓库内已有使用构建上下文和命名卷的 `compose.yaml`：

```bash
cp .env.example .env
docker compose up --build -d
```

浏览器入口仍然是 `http://127.0.0.1:8080/`，数据保存在 Docker 命名卷 `apace_apace-data` 中。这个流程适合开发或在本地构建镜像；日常部署优先使用上面的单文件示例。

### 飞牛 fnOS

飞牛版以 `platform=all` 的 FPK 同时支持 x86_64 与 ARM64，只通过飞牛统一网关访问（入口 `/app/apace`），不额外开放 TCP Web 端口。数据保存在应用私有目录 `${TRIM_PKGHOME}/data`，与桌面、Docker 的数据目录相互隔离。

PR 与 `main` 分支由 `fnOS debug package` 工作流生成无签名调试包；`v*` 标签发布时由 `release` 环境中的 `fnos-signing` 环境签名正式包。设计、目录、生命周期与签名说明见 [飞牛 fnOS 打包与隔离设计](docs/fnos.md)，跨平台边界见 [跨平台功能隔离与兼容标准](docs/cross-platform-isolation.md)。

## 核心能力

### 多服务商路由

一条隧道配置可以只使用一个服务商，也可以同时启用全部四个服务商。所有路由共享本地目标和健康检查配置，但公网地址、运行状态、日志、复制操作和二维码彼此独立。

| 优先级 | 服务商 | 核心模式 | 典型公网域名 | 说明 |
| --- | --- | --- | --- | --- |
| 1 | Cloudflare Quick Tunnel | 托管或本地文件 | `*.trycloudflare.com` | 官方临时隧道，默认首选；支持检查、安装、更新、选择外部 `cloudflared` 和回滚上一版本。 |
| 2 | localtunnel | 内置 | `*.loca.lt`、`*.localtunnel.me` | 内置 Go 客户端，直接向 localtunnel 公共服务申请隧道。 |
| 3 | Serveo | 内置 SSH | `*.serveo.net`、`*.serveousercontent.com` | 内置 SSH 客户端，通过 `serveo.net` 建立远端转发。 |
| 4 | localhost.run | 内置 SSH | `*.localhost.run`、`*.lhr.life` | 内置 SSH 客户端，通过 `localhost.run` 建立远端转发。 |

服务商核心有三种模式：

| 模式 | 适用对象 | 行为 |
| --- | --- | --- |
| `BUILTIN` | localtunnel、Serveo、localhost.run | 运行在 Apace 进程内，不依赖额外二进制。 |
| `MANAGED` | Cloudflare | 从 Cloudflare 官方 Release 下载，校验 SHA-256 后保存到数据目录，可更新和回滚。 |
| `EXTERNAL` | Cloudflare | 使用指定的本地 `cloudflared` 可执行文件路径。 |

托管核心可以选择 GitHub 或下载镜像，也可以测速优选最快源。版本号与期望 SHA-256 只从 Cloudflare 官方 Release 元数据读取；镜像仅用于传输文件，官方元数据不可用时 Apace 会拒绝安装或更新，而不会信任镜像自行提供的校验值。

启用多个服务商后，可以单独启动缺失的路由、停止全部路由、刷新全部链接或调整服务商集合。发起新的运行前可指定用于当前展示的主服务商，API 返回时仍会按 Cloudflare、localtunnel、Serveo、localhost.run 的优先级规范化顺序。

### 健康分数与降级

每次检查都会请求本地目标和公网链接，并记录 HTTP 状态、延迟、检查时间和错误：

| 检查项 | 分值 |
| --- | ---: |
| 运行会话仍存活 | 30 |
| 本地目标可达且状态码符合预期 | 25 |
| 公网入口可达且状态码符合预期 | 35 |
| 公网延迟不超过 800 ms | 10 |

| 健康状态 | 分数 | 含义 |
| --- | --- | --- |
| `HEALTHY` | 85-100 | 本地和公网链路均正常，且公网响应较快。 |
| `USABLE` | 60-84 | 链路可用，但存在延迟或部分检查失败。 |
| `DEGRADED` | 0-59 | 公网链路不可用或连续失败，需要人工处理。 |

公网检查连续失败三次后，运行状态会进入 `DEGRADED`。Apace 不会静默重连、自动换服务商或把旧链接当作健康链接；这样可以明确区分“后台进程存在”和“用户真的打得开”。

### 静态 HTML 发布

除了转发本机 HTTP 服务，还可以直接上传静态文件或文件夹：

- 必须至少包含一个 `.html` 文件。
- 优先使用根目录 `index.html`；不存在时选择层级最浅的 HTML 文件作为入口。
- 每个静态站点由 Apace 内置的独立 loopback HTTP 服务提供，因此 TCP 型服务商也能直接转发，不依赖共享路径前缀。
- 文件数量和大小限制为：最多 500 个文件、单文件 20 MiB、总计 100 MiB、相对路径最多 1024 字节。
- 静态站点保存在数据目录的 `static/` 中，删除前必须先解除隧道引用。

### 日志与运行记录

- 按隧道和服务商保留结构化运行日志，可按 `INFO`、`WARN`、`ERROR` 和关键词筛选。
- 每次运行分别记录 `STARTING`、`ONLINE`、`DEGRADED`、`ERROR`、`INTERRUPTED` 等状态。
- 应用异常退出后，未正常结束的运行会在下次启动时标记为 `INTERRUPTED`。
- 运行历史保留天数可在设置中调整；默认是 30 天。

## REST API 与 MCP

REST 与 MCP 默认关闭，必须在 **设置 > 本机接口** 中手动启用。两者共用一个仅限 loopback 的监听地址，默认是 `127.0.0.1:17890`，但使用相互独立的 Bearer Token。

| 入口 | 默认地址 | Token 来源 | 默认 Token 文件 |
| --- | --- | --- | --- |
| REST API | `http://127.0.0.1:17890/api/v1` | `APACE_API_TOKEN` | `api-token` |
| MCP | `http://127.0.0.1:17890/mcp` | 独立 MCP Token | `mcp-token` |

在 Docker 浏览器版中，Web 服务会把这两个路径代理到内部 loopback 监听器，因此只需要发布 `8080`：

```text
http://127.0.0.1:8080/api/v1
http://127.0.0.1:8080/mcp
```

公开的 REST 元数据端点：

```text
GET /api/v1/health
GET /api/v1/openapi.json
GET /api/v1/docs
```

其他 REST 资源需要：

```http
Authorization: Bearer <rest-token>
```

示例：

```bash
curl -sS http://127.0.0.1:17890/api/v1/health

curl -sS \
  -H "Authorization: Bearer $APACE_API_TOKEN" \
  http://127.0.0.1:17890/api/v1/tunnels
```

REST API 提供 OpenAPI 3.1 契约、游标分页、乐观版本控制和 `Idempotency-Key` 写入幂等。静态站点上传使用 multipart，因此不会被当作可重放写入。

### MCP 接入

启用 MCP 后，可以在支持 Streamable HTTP 的客户端中配置：

```json
{
  "mcpServers": {
    "apace": {
      "url": "http://127.0.0.1:8080/mcp",
      "headers": {
        "Authorization": "Bearer <mcp-token>"
      }
    }
  }
}
```

桌面版将 URL 换成 `http://127.0.0.1:17890/mcp`。

| 权限 | 数据范围 | 操作范围 |
| --- | --- | --- |
| 基础 | 最近 30 天的隧道、运行、日志和 Webhook；当前服务商配置 | 只读。 |
| 进阶 | 与基础相同的最近 30 天数据 | 可创建或启动隧道、执行健康检查；不能停止或替换活动运行，也不能修改或删除已有配置。 |
| 完全 | 全部历史数据和配置 | 可管理 MCP 暴露的隧道、服务商、核心、静态站点、Webhook、投递设置、运行时变量和备份。 |

切换到完全权限需要显式确认风险；监听地址、权限切换和 Token 轮换始终只能在应用界面中完成。REST Token 不能用于 MCP，MCP Token 也不能用于 REST。

完整契约见 [api/openapi.yaml](api/openapi.yaml)。

## Webhook 与运行时变量

每条隧道可以配置多个 Webhook 订阅，根据事件异步通知外部系统：

| 事件 | 触发时机 |
| --- | --- |
| `tunnel.log.created` | 产生结构化运行日志。 |
| `tunnel.state.changed` | 运行状态变化。 |
| `tunnel.health.changed` | 完成一次健康检查。 |
| `tunnel.url.changed` | 获得或替换公网地址。 |
| `tunnel.run.ended` | 一次运行结束。 |
| `webhook.test.requested` | 从设置界面发送测试事件。 |

投递能力包括：

- 至少一次投递，`408`、`429`、`5xx` 和网络错误按指数退避重试。
- 使用 Standard Webhooks 兼容的 HMAC-SHA256 签名头。
- 入队时冻结 URL、Header 和正文快照，后续变量变化不会改变已排队请求。
- 记录投递状态、尝试次数、响应和错误，并支持手动重放。
- 默认拒绝回环、私有和内网地址；每次重定向都会重新执行目标校验，降低 SSRF 风险。
- 全局关闭后不再领取新投递；连续失败达到阈值可自动停用订阅。

模板使用安全的 `{namespace.name}` 变量语法，不执行 JavaScript、Go 模板或任意命令。可用于系统、服务、隧道、健康、运行结果和事件上下文，并按文本、URL、Header、JSON 或脚本参数目标进行编码。

```text
https://YOUR-WEBHOOK-HOST/apace?tunnel={tunnel.name}&event={event.type}
```

详细规范：

- [Webhook 投递规范](docs/WEBHOOKS.md)
- [运行时变量规范](docs/RUNTIME_VARIABLES.md)

## 架构

```mermaid
flowchart LR
  User["浏览器 / Wails 桌面界面"] --> UI["frontend-kit 单页（无框架 / 无打包器）"]
  Agent["自动化客户端"] -->|"Bearer Token"| API["REST API / MCP"]
  UI --> Core["Go 应用服务"]
  API --> Core

  Core --> DB[("SQLite")]
  Core --> Health["本地 + 公网健康检查"]
  Core --> Static["静态站点 loopback 服务"]
  Core --> Webhooks["Webhook 调度与签名"]
  Core --> Target["本机 HTTP 目标"]

  Core --> CF["Cloudflare Quick Tunnel"]
  Core --> LT["localtunnel"]
  Core --> SV["Serveo"]
  Core --> LR["localhost.run"]

  CF --> Internet["临时公网链接"]
  LT --> Internet
  SV --> Internet
  LR --> Internet
```

桌面版和浏览器版共用同一个 Go 应用服务、SQLite 存储、隧道运行器、REST API 和 MCP 实现。Docker 镜像只是用浏览器 UI 替代 Wails 原生窗口，并在镜像内打包前端资源。

## 数据、备份与恢复

默认数据目录：

| 平台 | 路径 |
| --- | --- |
| macOS | `~/Library/Application Support/Apace/` |
| Windows | `%APPDATA%\Apace\` |
| Linux | `${XDG_DATA_HOME:-$HOME/.local/share}/Apace/` |
| Docker | `/data`，由命名卷 `apace-data`（Compose 项目 `apace` 下为 `apace_apace-data`）持久化 |

可通过 `APACE_DATA_DIR` 覆盖。目录内容如下：

```text
apace.db       SQLite 数据库
logs/          隧道运行日志
cores/         托管的 cloudflared 版本
static/        已发布静态站点和清单
api-token      REST API Token
mcp-token      MCP Token
webhook.key    Webhook 密钥加密材料
backups/       SQLite 一致性备份
```

应用内的 **备份数据** 会创建 SQLite 一致性快照；恢复时会先验证数据库、迁移版本和关联完整性，再创建一份恢复前安全备份。数据库备份不包含日志、Provider 核心、静态站点和 Token 文件。

需要备份完整数据卷时，先停止容器，并继续以应用用户身份打包命名卷：

```bash
docker compose stop apace
docker compose run --rm --no-deps -T --entrypoint tar apace czf - -C /data . > apace-data-backup.tar.gz
docker compose start apace
```

恢复前停止容器并清理当前数据卷，再从备份归档恢复：

```bash
docker compose stop apace
docker compose run --rm --no-deps -T --entrypoint sh apace -c 'find /data -mindepth 1 -delete'
docker compose run --rm --no-deps -T --entrypoint tar apace xzf - -C /data < apace-data-backup.tar.gz
docker compose start apace
```

## 安全边界

- **Web 控制台没有账号登录。** 默认 Compose 只绑定 loopback；需要对外访问时，必须由防火墙或认证反向代理保护后再放行。
- **REST/MCP 默认关闭。** 启用后仅允许 loopback 地址，Token 文件在 POSIX 系统上使用 `0600` 权限，Token 值不会写入日志。
- **完全 MCP 权限具有破坏性。** 可在启用前创建备份，并限制连接到哪些 MCP 客户端。
- **Webhook 默认禁止私有目标。** 只有明确允许时才能访问内网端点；生产接收方应验证 HMAC 签名并按 `webhook-id` 去重。
- **SSH 主机指纹固定在本地。** 指纹变化会阻止连接，只有确认服务端变更后才能重置。
- **全平台非 root 运行。** Docker 固定使用 `10001:10001`、只读根文件系统、移除全部 Linux capabilities 并启用 `no-new-privileges`；fnOS 服务以 `apace_user:apace_group` 运行；桌面版与 Web 版以当前普通用户运行。所有入口拒绝以 root 或 Windows 管理员身份启动，数据目录收紧为 `0700`，数据库、Token 与密钥文件收紧为 `0600`，新文件默认使用 umask `077`。不要通过 `user: "0:0"` 或其他方式提权运行。
- **临时隧道不适合传敏感数据。** 不要把数据库、管理后台或未授权接口直接暴露到公网，也不要依赖服务商提供持久可用性或保密承诺。

以下场景不在当前产品范围内：Cloudflare 命名隧道、自定义域名、账号登录、TCP/UDP 隧道、云同步、远程无认证管理门户。

## 故障排查

| 现象 | 处理方式 |
| --- | --- |
| 无法打开控制台 | 确认容器状态为 `healthy`，检查 `8080` 是否被占用或防火墙拦截；也可把宿主机端口改为 `18080:8080`。 |
| 容器内目标显示不可达 | 不要填写 `127.0.0.1`，改为 `http://host.docker.internal:<端口>`；宿主机服务不能只监听回环地址。 |
| REST 或 MCP 返回 404/disabled | 先在设置中启用对应接口；Docker 版通过 `8080` 代理访问，不要额外发布 `17890`。 |
| 公网链接返回服务商警告页 | 服务商可能要求浏览器交互或限制临时流量；查看运行日志并测试健康检查路径。健康检查只对已知临时域名执行。 |
| 公网连续失败但进程仍在 | 这是 `DEGRADED` 的设计目标。检查公网域名、服务商状态和本地响应，Apace 不会自动切换链接。 |
| Cloudflare 提示未安装 | 在服务商页面检查核心，再安装托管版本；也可选择本地 `cloudflared` 文件。更新会验证官方 SHA-256。 |
| SSH 服务商拒绝连接 | 检查 `serveo.net` 或 `localhost.run` 的 SSH 可达性，并确认主机指纹没有被意外变更。 |
| Docker 中 Serveo 或 localhost.run 失败 | Serveo 会优先尝试 SSH `22` 并在连接失败时回退到 `443`；localhost.run 需要容器可访问出站 SSH `22`。若目标是宿主机服务，目标地址必须使用 `host.docker.internal`，不能使用容器内的 `127.0.0.1`。 |
| 启动时报 `must not run as root` | 删除 compose 中的 `user: "0:0"` 或命令行 `--user 0`，保持镜像默认的 `10001:10001`；fnOS 需以包用户启动。 |
| 数据目录写入失败 | 保持默认的 `10001:10001` 与命名卷；若改为绑定挂载，或数据由旧版 root 容器创建，先由宿主管理员把目录所有者交给 `10001:10001`，不要用 `user: "0:0"` 提权。 |

## 开发与构建

推荐工具链与仓库锁定版本一致：

- Go 1.26+
- Node.js 24.11+
- pnpm 11.25+
- Docker Compose v2，仅容器流程需要
- Wails v3 原生桌面依赖，仅构建桌面窗口需要
- Linux 打包额外需要 GTK4、WebKitGTK 6.0、`librsvg2-bin` 和原生架构构建环境

安装前端依赖并运行测试：

```bash
make install
make test
```

构建桌面应用：

```bash
make build-desktop
./bin/apace-desktop
```

连接真实本地服务调试前端界面：

```bash
make frontend
go run ./cmd/apace-web
```

在另一个终端启动前端静态服务器：

```bash
make dev
```

`scripts/serve.mjs` 默认运行在 `http://127.0.0.1:5173/`，直接伺服 `frontend/` 源码目录
（无打包器，改完刷新即可），并把 `/ui-api` 与 `/wails` 代理到
`http://127.0.0.1:8080`（可用 `APACE_WEB_API` 覆盖）。页面直接读取当前本地 SQLite
数据和真实隧道状态。

直接运行浏览器版：

```bash
pnpm --dir frontend build
go run ./cmd/apace-web
```

默认访问 `http://127.0.0.1:8080/`，可通过 `APACE_DATA_DIR` 和 `APACE_WEB_LISTEN` 调整数据目录与监听地址。

验证或交叉编译飞牛 fnOS 运行时（不需要 fnOS 设备）：

```bash
make test-fnos
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags fnos -o bin/apace-fnos ./cmd/apace-fnos
```

检查 macOS、Windows、Linux 与 fnOS 的构建图和源文件隔离：

```bash
make check-isolation
```

FPK 打包、签名与发布由 GitHub Actions 完成，步骤与本地验证范围见 [飞牛 fnOS 打包与隔离设计](docs/fnos.md)。

常用命令：

| 命令 | 作用 |
| --- | --- |
| `make install` | 安装前端依赖（frontend-kit 单页零依赖，保留空步骤以兼容 CI）。 |
| `make dev` | 启动连接本地 Apace 服务的前端开发服务器。 |
| `make frontend` | 构建前端（静态拷贝到 `frontend/dist`，无打包器）。 |
| `make logo` | 从品牌 SVG 重建应用图标、浏览器图标和 Windows 资源。 |
| `make test` | 构建前端、运行 Go 测试和前端 `node --test` 静态检查。 |
| `make test-race` | 运行 Go 竞态检测。 |
| `make test-fnos` | 构建前端，运行 `fnos` 标签的测试与 `vet`。 |
| `make check-isolation` | 校验默认依赖图、macOS / Windows / Linux 平台文件选择、fnOS 隔离与前端相对路径。 |
| `make vet` | 运行 `go vet`。 |
| `make verify` | 依次运行测试、竞态检测和 vet。 |
| `make build-desktop` | 生成 `bin/apace-desktop`。 |
| `make package-release` | 生成各平台原生桌面发布文件与校验和。 |
| `make openapi` | 使用 Redocly 校验 OpenAPI 契约。 |
| `make docker-build` | 使用仓库 Compose 构建镜像。 |
| `make docker-up` | 构建并后台启动。 |
| `make docker-verify` | 校验 Compose 配置。 |
| `make docker-down` | 停止容器并保留命名卷。 |
| `make docker-logs` | 跟踪应用日志。 |

## 版本与发布

当前版本：`0.9.10`。根目录 `VERSION` 是版本源，Go 默认版本、OpenAPI、前端包、Dockerfile、Compose 和 `.env.example` 的一致性由 `go test ./internal/version` 校验。

本地生成桌面发布包：

```bash
make package-release
```

默认生成当前主机平台的发布文件。也可以显式指定可在当前主机构建的目标：

```bash
TARGETS="windows/386 windows/amd64 windows/arm64" make package-release
```

输出位于 `dist/release/`，按平台和架构直接生成可运行或可安装格式：

| 平台 | 架构 | Release 格式 |
| --- | --- | --- |
| Windows | x86（386）、x64（amd64）、ARM64 | `.exe` |
| macOS | Intel（amd64）、Apple Silicon（arm64） | `.dmg` |
| Linux | amd64、ARM64 | 无扩展名的 ELF、`.deb`、`.rpm`、`.AppImage` |
| 飞牛 fnOS | x86_64 与 ARM64 通用 | `.fpk` |

macOS 的 `.app` 内置 `apace.icns` 并由 `CFBundleIconFile` 引用；Windows
`.exe` 嵌入多尺寸 ICO；Wails 运行时同时加载同一品牌 PNG，用于 Dock、
任务栏、窗口和系统对话框。Linux 包安装到 `/usr/bin/apace-desktop`，同时
包含桌面入口以及 SVG 和多尺寸 PNG 图标。DEB/RPM 声明 GTK4 与 WebKitGTK 6.0
运行依赖；AppImage 打包 GTK/WebKit 运行库。Linux 构建使用 cgo，并要求在相同
CPU 架构的原生 Linux 机器或 CI runner 上执行。默认同时生成 `SHA256SUMS`，
发布工作流会在合并全部平台后统一生成一次校验和。

macOS `.app` 在生成 DMG 前会执行一次 ad-hoc 临时签名，修复构建产物自身的
Bundle 签名错误。临时签名不包含 Developer ID、时间戳或 Apple 公证，下载版
仍可能被 Gatekeeper 拦截并需要用户手动放行。DMG 根目录同时包含指向
`/Applications` 的快捷链接，用户可将 `Apace.app` 直接拖入该链接完成安装。

Web 运行时只用于 Docker 镜像，不再为 macOS、Windows 或 Linux 生成独立 Web 包。

推送与 `VERSION` 完全一致的 `v*` 标签后，GitHub Actions 会：

1. 校验版本、运行测试和 vet，并用 `check-platform-isolation.sh all` 校验各平台构建图。
2. 在 macOS runner 独立构建并验证 Intel/Apple Silicon DMG；在 Windows runner 独立构建并校验 x86/x64/ARM64 EXE 的 PE 架构与图标资源。
3. 在原生 Linux amd64/ARM64 runner 构建 ELF、DEB、RPM 和 AppImage。
4. 在原生 x86_64/ARM64 runner 构建静态 fnOS 二进制，并在 `fnos-signing` 环境中签名 `platform=all` 的 `.fpk`。
5. 合并全部平台文件（含 `.fpk` 与 `.fpk.sha256`），生成统一的 `SHA256SUMS` 并发布 GitHub Release。
6. 单独构建 `linux/amd64`、`linux/arm64` 多架构 Docker 镜像，发布到 GHCR 和 Docker Hub，并为正式标签生成 `latest`。

GHCR 使用工作流自带的 `GITHUB_TOKEN`。Docker Hub 发布前需要在仓库 Secrets 中配置 `DOCKERHUB_USERNAME` 和 `DOCKERHUB_TOKEN`；镜像命名空间默认使用 `xigemax`，可通过仓库变量 `DOCKERHUB_NAMESPACE` 覆盖。

正式 fnOS 包要求仓库已创建 Environment `fnos-signing`，并在该环境的 Secrets 中成对配置 `FNOS_SIGNING_KEY_B64` 与 `FNOS_SIGNING_CERT_B64`；缺少任一 Secret 时签名任务直接失败，不会退回未签名包。PR 调试包不读取这两项 Secret。

GitHub Release 正文由 `.github/release-notes/download-guide.md` 生成，按下载向导列出 Windows、macOS、Linux、飞牛 fnOS 与 Docker 的下载入口，再附上 GitHub 自动汇总的本版变更。

示例：

```bash
git tag v0.9.10
git push origin v0.9.10
```

镜像地址：

```text
ghcr.io/xigemax/apace:latest
ghcr.io/xigemax/apace:0.9.10
xigemax/apace:latest
xigemax/apace:0.9.10
```

`com.apple.quarantine` 由用户所在 Mac 在下载完成后添加，GitHub Actions
无法在发布端清除或影响该属性。请先核对 `SHA256SUMS`，再按操作系统提示放行；
不要通过关闭 Gatekeeper、SmartScreen 或系统完整性保护来规避验证。

## 项目结构

```text
cmd/apace-desktop/       Wails v3 桌面入口
cmd/apace-web/           浏览器版入口，Docker 镜像使用
cmd/apace-fnos/          飞牛 fnOS 统一网关入口（`fnos` 构建标签）
internal/app/            共享应用服务、运行和备份编排
internal/api/http/       REST API、MCP、鉴权与幂等处理
internal/health/         本地与公网健康检查
internal/provider/       Cloudflare、localtunnel 和 SSH 服务商
internal/staticweb/      静态站点存储、入口选择和 loopback 服务
internal/store/sqlite/   SQLite 模型、迁移、仓库和备份
internal/webhook/        Webhook 调度、签名、重试和 SSRF 防护
internal/webui/          浏览器 UI 托管、RPC 和 API 代理
internal/fnos/           fnOS 路径、Unix Socket 网关与生命周期（`fnos` 构建标签）
frontend/kit/            frontend-kit v2.0.0 套件（L1–L5，原样未改）
frontend/app/            L6 业务：app.css / tokens-apace.css / app.js / ui.js / stage.js / qr.js …
frontend/scripts/        构建（拷贝到 dist）与本地开发服务器
frontend/tests/          node --test 静态检查（套件零改动、硬规则、i18n 覆盖、QR 黄金摘要）
packaging/fnos/          fnOS FPK 打包模板（manifest、入口、图标、生命周期脚本）
api/openapi.yaml         REST API 的规范契约
docs/                    设计、Webhook、运行时变量等文档
```

## 延伸阅读

- [视觉系统](DESIGN.md)
- [UI 组件与交互规范](docs/UI_SYSTEM.md)
- [设计哲学](docs/DESIGN_PHILOSOPHY.md)
- [视觉方向说明](docs/design/LOCAL_RELAY_DESK.md)
- [实现计划](docs/IMPLEMENTATION_PLAN.md)
- [Webhook 投递规范](docs/WEBHOOKS.md)
- [运行时变量规范](docs/RUNTIME_VARIABLES.md)
- [飞牛 fnOS 打包与隔离设计](docs/fnos.md)
- [跨平台功能隔离与兼容标准](docs/cross-platform-isolation.md)
- [OpenAPI 3.1 契约](api/openapi.yaml)

## 许可证

Apace 使用 [GNU General Public License v3.0](LICENSE) 发布，SPDX
标识符为 `GPL-3.0-only`。
