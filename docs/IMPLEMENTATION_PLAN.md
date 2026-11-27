# Apace快速隧道实施规划

版本：1.0  
日期：2026-11-23  
状态：首版已实现，持续验证中

## 1. 产品目标

Apace快速隧道是一款本地桌面工具，用于把本机 HTTP/HTTPS 地址快速发布为互联网临时链接。

首版必须完成：

- Vue 3 图形界面，Go 后端，SQLite 本地持久化。
- 支持 macOS、Windows、Linux。
- 支持 Cloudflare Quick Tunnel、localtunnel、Serveo、localhost.run。
- 用户可创建、启动、停用、更新链接、更换服务商。
- Cloudflare 默认排序第一并默认选中。
- 穿透地址自动保存，重启应用后恢复。
- 随机公网链接一键复制，并可按需生成二维码。
- 展示服务商状态、隧道状态、健康度、延迟和最后检查时间。
- 在应用内检查、配置、更新可更新的客户端核心文件。
- 提供版本化的标准 REST API、OpenAPI 3.1 文档和令牌鉴权。

首版边界：

- 只处理 HTTP/HTTPS 临时隧道，不处理 Cloudflare 命名隧道、固定域名、账号登录、TCP/UDP 隧道。
- 不做云端同步、远程控制或浏览器版管理后台。
- 不把公网链接发送给第三方二维码服务，二维码在本地生成。
- REST API 首版只用于本机自动化，默认监听回环地址，不直接作为公网服务暴露。

## 2. 推荐技术方案

| 领域 | 选择 | 原因 |
| --- | --- | --- |
| 桌面外壳 | Wails v3 | 原生打包 Go 与 Vue，支持 macOS、Windows、Linux，前后端绑定直接 |
| 前端 | Vue 3 + TypeScript + Vite | 组件化和类型绑定成熟，适合桌面工具 |
| 状态管理 | Pinia | 管理隧道列表、服务商和后端事件流 |
| UI 组件 | 自定义 Vue 组件 + CSS 设计令牌 | 保持 Local Relay Desk 视觉系统一致，避免组件库默认样式束缚 |
| 图标 | lucide-vue-next | 图标语义统一，避免手绘操作图标 |
| 二维码 | qrcode | 纯前端生成，不上传公网链接 |
| 后端 | Go 当前稳定版 | 跨平台编译、进程管理、网络和并发能力合适 |
| SQLite 驱动 | modernc.org/sqlite | 纯 Go，减少 CGO 和跨平台打包问题 |
| 数据访问 | database/sql + 显式 SQL | 数据量小，查询简单，不引入 ORM |
| 数据库迁移 | goose，迁移文件嵌入二进制 | 启动时可靠升级，禁止运行时临时改表 |
| 日志 | log/slog + 隧道独立日志文件 | 结构化事件，便于界面筛选和问题定位 |
| REST 服务 | Go 标准库 `net/http` | 依赖少，Go 1.24+ 路由模式足够表达 `/api/v1` 资源 |
| API 合同 | OpenAPI 3.1 | 先定义接口再实现，支持文档、校验和客户端生成 |

后端采用“轻量六边形”结构，而不是完整 Clean Architecture：

- 领域模型保持简单、可测试。
- 每个外部能力通过小型接口隔离。
- 所有依赖在应用启动点手动注入。
- 不引入 DI 框架，不建立全局容器。

服务商默认顺序：

1. Cloudflare Quick Tunnel
2. localtunnel
3. Serveo
4. localhost.run

排序值保存在数据库，但 Cloudflare 首次安装时固定为最高优先级。

## 3. 总体架构

```mermaid
flowchart LR
    UI[Vue 3 前端] <-->|Wails 绑定与事件| APP[Go 应用服务]
    EXT[本机脚本或第三方客户端] <-->|Bearer Token + REST| API[REST API /api/v1]
    API <--> APP
    APP --> PROFILE[配置与 Profile 服务]
    APP --> TM[Tunnel Manager]
    APP --> CORE[Provider Core Manager]
    APP --> HEALTH[健康检查器]
    APP --> REPO[SQLite Repository]

    TM --> CF[Cloudflare 适配器]
    TM --> LT[localtunnel 适配器]
    TM --> SV[Serveo SSH 适配器]
    TM --> LR[localhost.run SSH 适配器]

    CF --> CFB[托管 cloudflared 进程]
    LT --> LTC[内置 Go 协议客户端]
    SV --> SSHC[内置 Go SSH 客户端]
    LR --> SSHC

    HEALTH --> LOCAL[本地目标探测]
    HEALTH --> PUBLIC[公网地址探测]
```

应用只有一个 Go 进程拥有真实运行状态。前端只展示后端状态并发出结构化命令，不直接启动进程、不拼接命令、不读写凭据。

## 4. 目录规划

```text
apace/
├── cmd/
│   └── apace-desktop/          # Wails v3 桌面入口与绑定
├── internal/
│   ├── app/                    # 依赖装配、生命周期、领域用例
│   ├── api/http/               # 路由、中间件、请求与响应 DTO
│   ├── config/                 # 路径、默认值、配置校验
│   ├── domain/                 # Profile、Run、Provider、状态和错误
│   ├── store/
│   │   └── sqlite/             # 仓储实现、事务和迁移
│   ├── provider/               # 四家服务商与统一 Runner/Session 接口
│   │   └── core/               # Cloudflare 核心检查、安装、更新、回滚
│   ├── health/                 # 本地与公网健康探测
│   └── token/                  # Bearer Token 生成、读取和常量时间比较
├── api/
│   ├── openapi.yaml            # REST API 唯一合同来源
│   └── openapi.go              # 嵌入并将 YAML 转为 JSON
├── frontend/
│   ├── assets.go               # 嵌入构建后的 dist 资源
│   ├── src/
│   │   ├── components/          # 五个主视图、抽屉、二维码与通知
│   │   ├── lib/                 # Wails 绑定、格式化、焦点与动效工具
│   │   ├── stores/              # Pinia 状态和演示数据
│   │   ├── App.vue
│   │   └── styles.css           # Local Relay Desk 设计令牌与响应式样式
│   └── package.json
├── docs/
├── DESIGN.md                   # 可机读设计令牌与视觉系统说明
├── go.mod
└── Makefile
```

不创建 `pkg/`，除非后续需要向外部项目提供公共 Go 包。

## 5. 运行状态模型

运行状态和“是否启用”是两个独立概念：

- `enabled`：用户允许该隧道存在，可参与自动启动。
- `run_state`：当前这次运行的生命周期状态。

```mermaid
stateDiagram-v2
    [*] --> Stopped
    Stopped --> Starting: start
    Starting --> Online: URL 已发现且进程存活
    Starting --> Error: 启动失败或超时
    Online --> Degraded: 连续健康检查失败
    Degraded --> Online: 恢复成功
    Online --> Stopping: stop
    Degraded --> Stopping: stop
    Error --> Stopping: stop
    Stopping --> Stopped: 清理完成
```

操作语义：

- “停用”：停止运行，并把 `enabled` 设为 `false`，禁止自动启动。
- “停止”：只停止本次运行，保留启用状态。
- “更新链接”：停止当前运行后立即用相同 Profile 和服务商重新启动，产生新链接。
- “更换服务商”：先停止当前运行，再使用新服务商启动，保留本地目标和健康配置。
- 启动操作必须幂等，重复点击不会创建两个会话。
- 同一 Profile 的启动、停止、重启必须串行化。

## 6. 服务商实现

### 6.1 能力矩阵

| 服务商 | 客户端形态 | 公网链接 | 独立核心更新 | 说明 |
| --- | --- | --- | --- | --- |
| Cloudflare Quick Tunnel | 托管 `cloudflared` 二进制 | `*.trycloudflare.com`，每次启动变化 | 支持 | 默认服务商，有官方二进制更新能力 |
| localtunnel | 内置 Go 协议客户端 | 由服务端返回随机地址 | 随应用更新 | 不要求用户安装 Node |
| Serveo | 内置 Go SSH 客户端 | 由 SSH 服务端返回随机地址 | 随应用更新 | 不要求系统安装 OpenSSH |
| localhost.run | 内置 Go SSH 客户端 | 由 SSH 服务端返回随机地址 | 随应用更新 | 不要求系统安装 OpenSSH |

这里不把 localtunnel、Serveo、localhost.run 做成必须依赖外部可执行文件的形式。它们没有统一的官方独立核心文件，强行引入 Node、`lt` 或系统 `ssh` 会破坏“安装即用”和多端一致性。

“配置与更新核心文件”在产品中统一呈现为：

- Cloudflare：内置核心、托管下载、检查版本、更新、选择本地文件、回滚。
- 其他三家：显示“内置核心”及版本，开放协议端点、SSH 主机、端口等配置，核心随 Apace 应用更新。

如果后续明确要求所有服务商都支持外部客户端文件，再增加通用 External Runner，预计额外增加 2 到 3 个开发日。

### 6.2 Cloudflare Quick Tunnel

启动参数示例：

```text
cloudflared tunnel --url http://127.0.0.1:8080 --no-autoupdate
```

实现要点：

- 使用 `exec.CommandContext` 和独立参数，不调用 shell。
- stdout 与 stderr 同时扫描，提取唯一 `https://*.trycloudflare.com` 地址。
- 30 秒内没有发现 URL，则判定启动失败并终止进程树。
- 用户点击“更新链接”时停止旧进程并新建运行记录。
- Windows 不支持官方 `cloudflared` arm64 独立二进制时，允许通过 Windows x64 模拟运行，并在服务商页面显示平台说明。

核心管理：

- 首次使用前提示下载，不静默执行未知文件。
- 只从 Cloudflare 官方 GitHub Release 或 Cloudflare 官方包仓库获取。
- 安装到按版本隔离的目录，校验 SHA-256，再执行 `--version` 自检。
- 安装采用临时目录、校验、原子替换，保留上一版本作为回滚点。
- 更新前要求停止使用该核心的运行实例。
- 用户可选择一个已有的 `cloudflared` 文件，应用记录路径、版本和哈希，不自动更新外部文件。

### 6.3 localtunnel

首选方案是嵌入 Go 协议客户端，锁定具体提交版本，并增加本项目需要的超时、上下文取消和故障事件。

实现要点：

- 服务商端点默认使用官方服务，但允许高级配置修改，便于服务迁移或自托管。
- 随机地址从服务端响应读取，不硬编码域名格式。
- 连接断开必须转为明确的运行事件；首版不静默重连，由用户停止、更新链接或重新启动。
- 不自带 Node 运行时，不调用 `npx`。
- 对外访问可能遇到服务端提示页时，健康检查使用服务商支持的绕过请求头，并记录原始状态码。

### 6.4 Serveo 与 localhost.run

两者使用同一套团队内部 SSH 转发适配器，但各自保留独立的配置、URL 解析和健康策略。

标准 SSH 行为等价于：

```text
ssh -R 80:localhost:8080 serveo.net
ssh -R 80:localhost:8080 localhost.run
```

实现要点：

- 使用 `golang.org/x/crypto/ssh`，不依赖系统 `ssh` 命令。
- 默认端口 22；连接失败时允许回退到 443。
- 首次使用生成 Ed25519 客户端密钥，存放在应用数据目录，权限限制为当前用户。
- 首次连接显示服务器指纹；指纹变化时必须阻止自动连接并要求用户确认。
- 启用 SSH keepalive，避免长时间空闲后被中间设备断开。
- URL 从服务端会话输出中提取；解析器必须有版本化测试夹具。
- 主动输出连接、认证、转发和断线事件，不能只依赖最终退出码。
- Serveo 健康探测附带 `serveo-skip-browser-warning: true`，避免把反滥用提示页误判为目标服务。

## 7. Provider 适配接口

接口定义在消费者所在的 `internal/tunnel`，服务商实现位于各自的 `internal/provider/*`。

```go
type Runner interface {
    ID() domain.ProviderID
    Check(ctx context.Context, profile domain.Profile) (domain.CoreStatus, error)
    Start(ctx context.Context, req tunnel.StartRequest) (tunnel.Session, error)
}

type Session interface {
    Events() <-chan tunnel.Event
    Stop(ctx context.Context) error
}
```

设计约束：

- 每个 Session 有清晰的停止路径和事件通道关闭规则。
- URL 发现、健康状态和日志都通过事件推送给 Manager。
- 适配器不直接写数据库。
- 适配器不直接更新前端。
- 适配器不可接收前端传入的原始命令行参数。
- 所有外部调用都有超时，所有循环都监听 context。

## 8. 健康检查设计

健康检查分三层，避免把“进程还活着”误报为“公网可用”。

### 8.1 服务商预检

| 服务商 | 预检内容 |
| --- | --- |
| Cloudflare | 核心文件存在、可执行、版本可读取、目标域名 DNS 可解析 |
| localtunnel | 端点 HTTPS 可达，注册请求在超时内响应 |
| Serveo | TCP 连接、SSH 握手、服务器主机密钥匹配 |
| localhost.run | TCP 连接、SSH 握手、服务器主机密钥匹配 |

### 8.2 本地目标检查

- 解析保存的本地地址，只允许 `http` 和 `https`。
- 同时处理 `localhost` 指向 IPv4 或 IPv6 的情况。
- 发送带短超时的 HTTP 请求。
- 默认接受 200 到 399；用户可以在高级设置中修改期望状态码。
- 连接拒绝、TLS 错误、超时分别显示不同原因，不只显示“失败”。

### 8.3 公网链路检查

- 隧道 Online 后立即检查一次，随后每 30 秒检查，并加入少量随机抖动。
- 请求公网 URL 的 `health_path`，默认 `/`。
- 使用 `Cache-Control: no-cache` 和独立 `X-Apace-Probe` 值避免缓存误判。
- 不跨域跟随重定向，防止健康检查被利用为 SSRF。
- 只接受当前服务商允许的域名，不检查任意用户输入域名。
- 使用服务商特定请求头绕过提示页，但原始状态码和最终判定分开记录。
- 单次超时 5 秒，并用有界并发避免多隧道同时探测造成资源峰值。

### 8.4 健康度展示

健康分由以下维度组成：

| 维度 | 分值 |
| --- | --- |
| 会话或进程存活 | 30 |
| 本地目标可达 | 25 |
| 公网 URL 可达 | 35 |
| 公网延迟不高于 800ms | 10 |

显示规则：

- 85 到 100：健康。
- 60 到 84：可用，但有风险。
- 1 到 59：异常。
- 未运行：已停止。

连续 3 次公网探测失败后进入 `Degraded`。首版不自动重连，也不会在后台静默更换公网链接；用户可以手动执行健康检查、更新链接、停止后重新启动，或更换服务商。公共链接一旦变化，旧链接立即失效，界面必须明确显示新链接。

界面必须同时显示健康分、状态文字、最近延迟和最后检查时间。不能只用颜色表达状态。

## 9. SQLite 数据设计

概念实体：

### TunnelProfile

```text
id
name
local_url
provider_id
enabled
auto_start
health_path
health_interval_seconds
expected_status_min
expected_status_max
version
created_at
updated_at
```

### ProviderConfig

```text
provider_id
core_mode             builtin | managed | external
core_path
core_version
core_sha256
endpoint
ssh_host
ssh_port
priority
auto_update
updated_at
```

### TunnelRun

```text
id
profile_id
provider_id
public_url
state
started_at
ended_at
health_score
latency_ms
last_health_at
last_error
```

### AsyncOperation

```text
id
type
target_resource_id
state
progress
result_json
error_json
created_at
updated_at
expires_at
```

### IdempotencyRecord

```text
key
request_hash
operation_id
response_status
response_json
created_at
expires_at
```

### AppSetting

```text
key
value_json
updated_at
```

存储约束：

- SQLite 文件放在用户应用数据目录，不放在安装目录。
- 开启 WAL、外键和 busy timeout。
- 迁移文件嵌入应用，启动时按版本执行。
- 完整隧道日志写文件；数据库只保留最近状态和运行摘要。
- 启动时把遗留的 `Starting`、`Online`、`Degraded` 运行标记为中断，不信任上次保存的 PID。
- 默认保留最近 30 天运行记录，可在设置中调整。
- 异步操作记录保留 24 小时；幂等记录至少保留 24 小时，并通过唯一约束原子占位。
- API 与 MCP Token 不写入普通配置表。默认分别存放在应用数据目录的 `api-token` 和 `mcp-token` 文件，POSIX 权限为 0600；`APACE_API_TOKEN`、`APACE_MCP_TOKEN` 环境变量分别优先，轮换后旧 Token 立即失效。

建议数据目录：

- macOS：`~/Library/Application Support/Apace/`
- Windows：`%APPDATA%\Apace\`
- Linux：`$XDG_DATA_HOME/apace/`，缺省为 `~/.local/share/apace/`

## 10. 接口层

接口层分成两个入口，共享同一套应用服务和运行状态：

- Wails 绑定供 Vue 桌面界面使用。
- `/api/v1` REST API 供本机脚本、CLI 和其他软件集成。

禁止界面和 REST 各自实现业务逻辑。两者只能调用相同应用服务。

### 10.1 Wails 内部绑定

主要方法：

```text
ListProviders
CheckProvider
ConfigureProvider
InstallProviderCore
UpdateProviderCore
SelectProviderCoreFile
RollbackProviderCore

ListProfiles
CreateProfile
UpdateProfile
DeleteProfile
SetProfileEnabled

StartTunnel
StopTunnel
RefreshTunnelLink
ChangeTunnelProvider
RunHealthCheck

GetTunnelState
ListTunnelRuns
ReadTunnelLogs
ExportDiagnostics

GetAPISettings
UpdateAPISettings
RotateAPIToken
```

主要事件：

```text
tunnel:state
tunnel:url
tunnel:health
tunnel:log
provider:core-progress
provider:core-state
api:server-state
app:error
```

前端不保存唯一事实来源。任何操作成功后，以 Go 返回值和后续事件更新 Pinia store。

### 10.2 REST API 基础约定

- 基础路径固定为 `/api/v1`。
- 默认地址为 `http://127.0.0.1:17890`。
- API 首次安装默认关闭，在“API”页面启用；启用后只监听回环地址。
- 首版不支持直接绑定公网接口。需要远程访问时，由用户在受控反向代理上提供 TLS，首版不内置 TLS 终止。
- 除 `/health`、`/openapi.json` 和 `/docs` 外，所有请求必须携带 `Authorization: Bearer <token>`。
- Token 使用 `crypto/rand` 生成至少 256 位随机值，支持复制与轮换；轮换后旧 Token 立即失效。
- 请求与响应使用 UTF-8 JSON，响应字段使用 camelCase，枚举值使用 `UPPER_SNAKE_CASE`。
- 时间统一使用 RFC 3339 UTC，资源 ID 使用 UUIDv7 字符串。
- 每个响应返回 `X-Request-ID`；请求携带该头时原样接受并校验格式。
- JSON 请求体上限为 1 MiB，未知字段直接拒绝，避免拼写错误被静默忽略。
- API 只接受 `application/json`。错误响应使用 `application/problem+json`，遵循 RFC 9457。
- 不启用 Cookie 鉴权，默认不启用 CORS。非浏览器客户端直接使用 Bearer Token。
- 列表接口统一支持 `limit` 和 `cursor`，默认 20，最大 100。
- 对创建资源和耗时操作支持 `Idempotency-Key`。相同 Key 和相同请求体返回原结果；相同 Key 配不同请求体返回 `422`。
- 一个隧道配置可通过 `providerIds` 同时保存最多四个服务商；每个服务商最多一个
  活动 Run，数据库唯一键为 `(profile_id, provider_id)`。重复启动只补齐缺失路由。
- 隧道响应通过 `providerRuns` 返回每个服务商的最新 Run，旧客户端仍可只使用
  `providerId` 和 `currentRun`。
- 业务错误使用稳定错误码，不依赖错误文本。未知内部错误只返回通用描述和 Request ID。

错误示例：

```json
{
  "type": "https://apace.local/problems/tunnel-already-running",
  "title": "Tunnel already running",
  "status": 409,
  "detail": "The tunnel already has an active run.",
  "instance": "/api/v1/tunnels/019aa98e-7b4b-7c12-a4ef-59e2a4d7ff31/runs",
  "code": "TUNNEL_ALREADY_RUNNING",
  "requestId": "req_01JQZ3VQ7EJ8K6KB3GQ88YGW3T"
}
```

### 10.3 REST 资源

`POST` 创建异步操作时返回 `202 Accepted`、`Location` 和带 `operationId` 的响应体。客户端通过 `/operations/{operationId}` 轮询进度。

| 方法与路径 | 鉴权 | 语义 |
| --- | --- | --- |
| `GET /api/v1/health` | 否 | 存活检查、应用版本和 API 版本 |
| `GET /api/v1/openapi.json` | 否 | 返回 OpenAPI 3.1 合同 |
| `GET /api/v1/docs` | 否 | 本地 API 文档页面 |
| `GET /api/v1/providers` | 是 | 列出服务商、排序、核心状态和健康摘要 |
| `GET /api/v1/providers/{providerId}` | 是 | 获取服务商配置 |
| `PATCH /api/v1/providers/{providerId}` | 是 | 修改端点、SSH 端口、核心模式和优先级 |
| `POST /api/v1/providers/{providerId}/core-checks` | 是 | 创建核心检查操作 |
| `POST /api/v1/providers/{providerId}/core-installations` | 是 | 创建安装或更新操作 |
| `POST /api/v1/providers/{providerId}/core-rollbacks` | 是 | 创建回滚操作 |
| `GET /api/v1/tunnels` | 是 | 列出隧道配置，支持过滤和分页 |
| `POST /api/v1/tunnels` | 是 | 创建隧道配置，返回 `201` |
| `GET /api/v1/tunnels/{tunnelId}` | 是 | 获取隧道配置、当前 Run 和健康摘要 |
| `PATCH /api/v1/tunnels/{tunnelId}` | 是 | 部分更新，要求版本号匹配 |
| `DELETE /api/v1/tunnels/{tunnelId}` | 是 | 删除未运行隧道，返回 `204` |
| `GET /api/v1/tunnels/{tunnelId}/runs` | 是 | 列出历史运行 |
| `POST /api/v1/tunnels/{tunnelId}/runs` | 是 | 创建 Run 并启动隧道，返回 `202` |
| `GET /api/v1/runs/{runId}` | 是 | 获取 URL、状态、健康和错误 |
| `DELETE /api/v1/runs/{runId}` | 是 | 停止 Run，返回 `202` 或 `204` |
| `POST /api/v1/tunnels/{tunnelId}/health-checks` | 是 | 立即创建一次健康检查操作 |
| `GET /api/v1/tunnels/{tunnelId}/logs` | 是 | 返回分页日志事件 |
| `GET /api/v1/operations/{operationId}` | 是 | 获取异步操作状态和最终结果 |

资源状态：

- 启动使用 `POST /tunnels/{id}/runs`，不在 URL 中使用 `startTunnel`。
- 停止使用 `DELETE /runs/{id}`，不在 URL 中使用 `stopTunnel`。
- “更新链接”向同一隧道再次创建 Run，并设置 `replaceActive: true`。服务端在一个串行区间内停止旧 Run、创建新 Run。
- “更换服务商”先通过 `PATCH /tunnels/{id}` 修改 `providerId`；隧道正在运行时返回 `409`，API 客户端需先删除活动 Run。
- “停用”通过 `PATCH /tunnels/{id}` 设置 `isEnabled: false`；活动 Run 未停止时返回 `409`。
- 删除运行中的隧道返回 `409`，不隐式停止和删除。

启动 Run 的请求示例：

```json
{
  "replaceActive": false
}
```

异步响应示例：

```json
{
  "data": {
    "operationId": "019aa990-4df8-7f5e-8d55-c304eb5c9aa0",
    "runId": "019aa990-4e22-7bde-9444-3ffb55db0773",
    "state": "QUEUED"
  }
}
```

### 10.4 状态码与并发控制

| 状态码 | 使用场景 |
| --- | --- |
| `200` | 查询或同步更新成功 |
| `201` | 创建持久化资源成功 |
| `202` | 已接受异步操作 |
| `204` | 成功且无响应体 |
| `400` | JSON 格式错误、未知字段或非法查询参数 |
| `401` | Token 缺失或无效 |
| `404` | 资源不存在 |
| `409` | 状态冲突、版本冲突或资源正在运行 |
| `415` | Content-Type 不受支持 |
| `422` | 语义校验失败、幂等键复用但请求体不同 |
| `500` | 未预期内部错误 |

并发控制：

- `TunnelProfile` 和 `ProviderConfig` 包含递增 `version`。
- `PATCH` 必须携带当前 `version`；版本不匹配返回 `409 VERSION_CONFLICT`。
- Run 创建、停止、替换在 Tunnel Manager 中按隧道 ID 串行执行。
- 同一 `Idempotency-Key` 通过数据库唯一约束原子占用，不能使用“先查后插”。

### 10.5 API 生命周期

- API 服务和 Wails 应用共用同一个根 context。
- 应用启动后读取 API 设置；设置为启用时才监听端口。
- 端口占用时 GUI 继续可用，API 状态显示为 `ERROR`，允许修改端口后重试。
- Token 使用常量时间比较，禁止写入日志。
- API 默认关闭 CORS。后续若增加浏览器客户端，必须配置明确的白名单 Origin，不能使用 `*`。
- 应用退出时先停止 HTTP Server，再停止隧道和数据库。
- 首版不提供 SSE 或 WebSocket。状态变化通过操作轮询和资源查询获得。

## 11. 前端信息架构

主窗口建议尺寸 1180 x 760，最小尺寸 900 x 620。

左侧导航：

- 隧道
- 服务商
- 运行日志
- API
- 设置

### 隧道页

首屏直接展示可用工具，不做宣传型落地页。

顶部区域：

- 当前运行数、异常数、默认服务商。
- “新建隧道”主按钮。

隧道表格列：

- 名称与本地地址。
- 服务商。
- 公网链接。
- 状态与健康分。
- 延迟与最后检查时间。
- 操作。

操作按钮使用图标加必要短文本：

- 复制链接。
- 显示二维码。
- 更新链接。
- 更换服务商。
- 停止或停用。
- 查看日志。

公网链接使用等宽字体，单行截断，悬停显示完整地址。

### 新建与编辑抽屉

字段：

- 隧道名称。
- 本地穿透地址，默认恢复最近保存值。
- 服务商，Cloudflare 默认第一个。
- 自动启动。
- 健康检查路径与间隔。
- 高级选项：期望状态码、服务商特定端点或端口。

保存后立即写入 SQLite。编辑不要求先启动隧道。

### 二维码面板

- 在本地生成二维码。
- 可复制链接。
- 可下载 PNG。
- 不请求外部二维码 API。

### 服务商页

按优先级显示四行服务商，而不是大面积营销卡片。

每行展示：

- 名称。
- 核心类型与版本。
- 当前状态。
- 默认优先级。
- 配置、检查、更新或回滚按钮。

Cloudflare 行额外显示核心来源、哈希和运行中占用状态。

### 设置页

- 展示最近使用的本地穿透地址。
- 说明 SQLite、日志、核心文件和 Token 的本机数据目录。
- 展示 REST API 当前启用状态和平台边界。
- 展示应用版本、演示数据标识和未签名发布说明。
- 后续版本可增加日志保留周期、诊断导出和更新源设置。

### API 页面

- API 启用开关和当前监听状态。
- 固定的回环地址和端口，默认 `127.0.0.1:17890`。
- Base URL、OpenAPI 文档地址和文档导入按钮。
- Token 掩码展示、复制、轮换和最近轮换时间。
- API 启动失败原因，例如端口占用或权限不足。
- 不展示请求体历史，不对 Token 做持久化明文回显。

## 12. 视觉方向

界面定位是本地开发运维工具，强调扫描、比较和重复操作。

- 主背景使用中性浅灰，不使用装饰性渐变或光球。
- 主文字为深灰蓝，强调色为青绿色。
- 警告使用琥珀色，错误使用红色，状态必须同时有文字和图标。
- 表格行保持紧凑，避免卡片嵌套卡片。
- 控件圆角控制在 8px 以内。
- 操作工具栏固定尺寸，避免健康状态变化导致布局抖动。
- URL、端口、版本号和哈希使用等宽字体。
- 桌面宽度优先，同时在窄窗口下把表格操作收进图标菜单。
- 所有图标按钮提供可访问名称和悬停提示。

## 13. 安全设计

主要信任边界：

1. 用户输入进入本地地址、服务商配置和健康检查配置。
2. 官方网络响应进入核心下载和 SSH 主机验证流程。
3. 隧道客户端输出进入日志和 URL 解析。
4. 公网 URL 被用作健康探测目标。
5. 本机 REST 客户端可以修改配置、启动隧道和执行核心安装操作。

必须落实：

- 不通过 shell 执行命令，不使用用户输入拼接参数。
- 对服务商子域名、端口、路径、状态码做严格校验。
- 核心下载只允许 HTTPS 和官方主机，校验 SHA-256，原子替换。
- 外部核心路径由文件选择器获得，保存后再次确认可执行和版本。
- SSH 主机密钥固定，变化时要求用户确认。
- 健康检查不访问非服务商公网域名，不跨域跟随重定向。
- 日志清洗 ANSI 控制字符，防止终端控制序列污染界面。
- 本地地址允许回环和私有地址；非本地主机需要额外警告。
- 首次创建公网隧道时提示该链接公开可访问，不应暴露未授权服务。
- 数据库、日志、SSH 私钥文件只允许当前用户读取。
- 退出应用时先停止所有会话和进程组，再关闭数据库。
- REST API 默认关闭，启用后只绑定回环地址，避免局域网和公网直接访问。
- 所有写操作必须验证 Bearer Token；Token 不进入 URL、日志、诊断包或错误信息。
- API 请求体有大小限制，JSON 解码拒绝未知字段，路由不接受用户传入的命令或任意环境变量。
- OpenAPI 合同是唯一接口事实来源，处理器 DTO 必须与合同测试保持一致。
- API 错误响应不暴露绝对路径、核心下载 URL 的内部参数、数据库语句或堆栈。
- 不在 API 中提供“执行任意命令”或“读取任意文件”能力；外部核心路径只允许现有文件检查，并经过明确验证。

## 14. 跨平台与打包

构建矩阵：

| 系统 | 目标 | 产物 |
| --- | --- | --- |
| macOS arm64 | Apple Silicon | 未公证 DMG 或 ZIP |
| macOS amd64 | Intel | 未公证 DMG 或 ZIP，可与 arm64 合并为 Universal |
| Windows amd64 | 主流 Windows | 未签名安装包或便携版，包含 WebView2 引导 |
| Windows arm64 | ARM 设备 | x64 兼容运行，Cloudflare 使用官方 x64 核心 |
| Linux amd64 | 主流发行版 | AppImage 或 tar.gz，附带 deb |
| Linux arm64 | ARM 服务器或桌面 | AppImage 或 tar.gz |

实现约束：

- Wails 使用原生系统 WebView，不在产品内捆绑浏览器。
- Linux 构建环境需要 WebKitGTK 和 GTK 依赖，CI 使用固定发行版镜像。
- 首版不做 macOS 公证和 Windows 代码签名，发布产物会触发 Gatekeeper 或 SmartScreen 提示；测试和发布说明必须明确这是未签名构建。
- 不做应用签名不影响 Cloudflare 核心自身的 SHA-256 校验和来源限制。
- 桌面产物使用 Wails purego 后端，在固定 Ubuntu 24.04 runner 上交叉构建
  macOS、Windows 和 Linux 目标；发布前检查归档内二进制的目标架构。
- 发布目录同时生成 SHA-256 校验文件，便于用户校验下载的未签名应用包。

## 15. 测试策略

### 单元测试

- 本地地址解析和校验。
- 公网 URL 提取，覆盖四家服务的实际输出样本。
- Provider 参数构造。
- 运行状态机与重复启动、停止。
- 健康分计算和连续失败阈值。
- 日志脱敏和控制字符清理。
- SSH 主机指纹和 URL 解析。
- 核心版本比较和回滚选择。
- REST 错误映射、分页游标、幂等键和版本冲突。
- Bearer Token 生成、常量时间比较和轮换。

### 集成测试

- 临时 SQLite 数据库执行迁移、读写和重启恢复。
- 使用本地 `httptest` 服务模拟目标应用。
- 使用 Fake Provider 测试 Manager、事件、连续失败转 `DEGRADED` 和“不自动更换链接”。
- 使用真实 SQLite 文件测试 WAL 和并发读写边界。
- 构建标签隔离外部服务测试，PR 不依赖公网隧道稳定性。
- 使用 `httptest` 启动完整路由，验证 `/api/v1` 的鉴权、CRUD、`202` 操作轮询和状态码。
- 使用 OpenAPI 合同测试验证请求与响应结构，任何合同漂移都必须失败。
- 验证 API 只监听回环地址、Token 缺失返回 `401`、错误响应使用 `application/problem+json`。
- 验证重复的 `POST`、重复删除 Run 和并发启动不会产生两个活动会话。

### 外部服务测试

- 每晚或手动运行四家真实服务冒烟测试。
- 每个测试启动本地测试页面，创建隧道，探测公网 URL，然后停止。
- 记录服务不可用、限流和地域限制，不把第三方临时故障当作产品回归。

### 前端测试

- Vitest 测试状态映射、表单校验、复制和二维码输入。
- Vue Test Utils 测试关键交互。
- 使用模拟 Wails 绑定运行浏览器端视觉回归。
- 以 1180 x 760、1024 x 720 和 900 x 620 检查文本截断、表格和抽屉。
- 检查 API 页面的 Token 掩码、复制、轮换和端口错误状态。

### 完成门禁

```text
go test ./...
go test -race ./...
go vet ./...
gosec ./...
govulncheck ./...
redocly lint api/openapi.yaml
go test -tags=integration ./...
pnpm test
pnpm build
wails build
```

## 16. 实施阶段

| 阶段 | 预计工作量 | 交付内容 |
| --- | --- | --- |
| M0 技术验证 | 2 天 | Wails 空壳、四家服务最小连接实验、SSH URL 解析结论 |
| M1 工程基础 | 3 天 | 目录、SQLite、迁移、配置、Wails 绑定、REST 路由骨架、OpenAPI 骨架 |
| M2 隧道核心 | 5 天 | Provider 接口、Cloudflare、localtunnel、SSH 适配器、运行状态机 |
| M3 主要界面与 API | 4 天 | 隧道列表、创建抽屉、复制、二维码、停用、更新链接、换服务商、`/api/v1` 资源处理器 |
| M4 健康与日志 | 3 天 | 三层健康检查、健康分、连续失败转 `DEGRADED`、日志页和脱敏 |
| M5 核心管理 | 3 天 | cloudflared 安装、更新、外部文件、回滚、服务商配置 |
| M6 打包与加固 | 4 天 | macOS、Windows、Linux 未签名构建、CI、API 合同测试、安全与跨平台测试 |

单人开发预计 24 个工程日，按 5 周安排。M0 必须先做，因为 Serveo、localhost.run 的输出格式和 localtunnel 当前协议行为必须用真实连接确认后再冻结实现。

## 17. 验收标准

首版满足以下条件才视为完成：

1. 全新安装后，用户无需 Node 或 OpenSSH 即可使用 localtunnel、Serveo、localhost.run。
2. Cloudflare 首次使用可从应用内下载官方核心并成功创建 Quick Tunnel。
3. 生成链接后可在一次点击内复制，也可打开本地二维码面板。
4. 本地穿透地址在应用重启后仍然存在。
5. 可以停止、停用、更新链接和更换服务商，旧运行记录保留。
6. Cloudflare 默认排序第一并默认选中。
7. 健康检查能区分进程存活、本地目标异常和公网链路异常。
8. 连续三次公网失败后标记 `DEGRADED`，不自动重连；用户可手动检查、更新链接或更换服务商。
9. 应用退出后不残留 cloudflared 进程或 SSH 会话。
10. macOS、Windows、Linux 至少各通过一次打包产物冒烟测试。
11. 命令执行不使用 shell，核心下载校验哈希，SSH 主机密钥异常会被阻止。
12. 关键后端测试通过 race detector，SQLite 数据在升级和异常退出后可恢复。
13. macOS 和 Windows 发布产物为未签名版本，安装和启动提示行为记录在发布说明中。
14. API 页面可以启用本地 REST 服务、复制 Token、轮换 Token 并打开 OpenAPI 文档。
15. `/api/v1` 支持服务商、隧道、Run、健康检查、日志、核心操作和异步 Operation 的完整查询与控制。
16. 所有写接口在缺少或错误 Token 时返回 `401`，API 默认只监听 `127.0.0.1`。
17. 启动、停止和核心安装等耗时操作返回 `202`，客户端可通过 `operationId` 获得最终状态。
18. OpenAPI 合同通过 lint，合同测试与处理器的实际响应一致。

## 18. 主要风险

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| 临时隧道服务没有 SLA | 地址不可用、限流、服务停运 | 明确状态，提供换服务商，不把第三方故障伪装成产品成功 |
| Cloudflare Quick Tunnel 地址会变化 | 用户旧链接失效 | “更新链接”明确产生新运行，界面提示旧地址失效 |
| Serveo 反滥用提示页 | 健康探测误判 | 使用官方绕过请求头，并记录原始状态码 |
| localtunnel Go 客户端维护不足 | 协议变化或重连异常 | 锁定提交、增加本地适配测试，必要时维护最小协议实现 |
| SSH 服务器输出格式变化 | 无法提取公网 URL | 独立解析器、版本化样本、夜间真实服务测试 |
| Windows ARM64 缺少 Cloudflare 官方核心 | 核心不可用 | 使用 x64 兼容版本，并在服务商页显示限制 |
| 下载的二进制被杀毒软件拦截 | 首次启动失败 | 只使用官方来源、哈希校验，并允许手动选择已验证核心 |
| 应用未签名或未公证 | macOS Gatekeeper、Windows SmartScreen 提示 | 明确发布未签名构建，提供 SHA-256，不声称可绕过系统安全提示 |
| 本地 REST API 被其他进程滥用 | 未授权启停隧道或修改配置 | 默认关闭、回环监听、Bearer Token、请求体限制和审计日志 |
| API 合同与实现漂移 | 第三方客户端失效 | OpenAPI 作为唯一合同，合同测试和 CI diff 检查 |
| 企业代理阻断供应商 | 创建失败 | 提供代理策略和诊断导出，不盲目重试 |
| `localhost` 的 IPv4/IPv6 解析差异 | 本地探测成功但隧道转发失败 | 启动前测试实际解析地址，统一使用可达的回环地址 |
| 二维码暴露公网地址 | 未授权访问 | 仅在用户主动打开时显示，首次创建时提示公开访问风险 |

## 19. 已确定方案与待确认项

已确定：

- Wails v3、Vue 3、Go、SQLite。
- Cloudflare 第一优先。
- Cloudflare 使用托管核心，其余三家使用内置 Go 客户端。
- 二维码本地生成。
- 健康检查同时覆盖本地目标和公网链接。
- localtunnel、Serveo、localhost.run 首版使用内置 Go 客户端，不要求外部客户端文件。
- REST API 与 MCP 使用相互独立的 Bearer Token，默认只监听回环地址；MCP Token 不能调用 REST 管理接口。
- 不自动重连；连续公网失败只进入 `DEGRADED`，由用户决定恢复动作。
- 发布版本不要求 macOS 公证或 Windows 代码签名，提供 SHA-256 校验和明确的系统提示说明。

## 20. 建议下一步

首版代码和界面已完成，后续工作集中在真实服务验证和发布工程：

1. 在 macOS、Windows、Linux 原生环境分别执行桌面构建和安装后启动检查。
2. 使用真实本地服务验证四家临时隧道连接、URL 提取和停止清理。
3. 在目标系统验证 Gatekeeper、SmartScreen 和 WebView 运行时提示。
4. 生成 SHA-256 校验文件，并对 API、OpenAPI 合同和桌面工作流执行发布前冒烟测试。

