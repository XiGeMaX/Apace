# 运行时变量规范

本文定义 Apace 运行时变量注册表、模板语法、编码方式、缓存边界和错误语义。变量用于 Webhook URL、JSON 正文、HTTP Header，以及后续脚本参数等动态配置场景。

## 1. 设计边界

- 只解析已注册变量，不执行 JavaScript、Go 模板、表达式、函数调用或任意命令。
- 变量键区分大小写，采用点分命名空间，例如 `tunnel.url`、`event.type`。
- 每次渲染都绑定当前隧道上下文；隧道变量不会跨隧道复用缓存。
- 外部系统只能看到非敏感变量目录。`secret` 级别的 Provider 不会出现在 `/api/v1/variables`。
- Webhook 投递在入队时完成求值，后续重试复用冻结的 URL、Header 和正文，不重新读取变量。

## 2. 模板语法

变量 token 使用单花括号：

```text
{namespace.name}
```

示例：

```text
https://YOUR-WEBHOOK-HOST/apace?tunnel={tunnel.name}&event={event.type}
```

JSON 对象或数组自身的花括号必须转义为双花括号：

```json
{{
  "event": "{event.type}",
  "tunnel": "{tunnel.name}",
  "url": "{tunnel.url}"
}}
```

求值后得到：

```json
{
  "event": "tunnel.url.changed",
  "tunnel": "设计预览",
  "url": "https://YOUR-TUNNEL-HOST"
}
```

转义规则：

| 输入 | 输出 |
| --- | --- |
| `{{` | 字面量 `{` |
| `}}` | 字面量 `}` |
| `{event.type}` | 已注册变量的值 |

键只允许 ASCII 字母开头，后续允许字母、数字、下划线、点和连字符。键中不允许空格、引号、运算符或表达式。

## 3. 编码目标

同一变量可写入不同目标，编码方式不同：

| 目标 | 值 | 示例 |
| --- | --- | --- |
| `text` | 原始文本 | `Apace` |
| `url` | 原样插入后校验完整 URL | `https://host/hook?name={tunnel.name}` |
| `url_component` | URL 查询参数转义 | `Apace%20Webhook` |
| `json` | 字符串内转义，属性位置输出类型化 JSON | `"Apace"` 或 `42` |
| `header` | 原样输出，但拒绝 CR、LF、NUL | `tunnel.url.changed` |
| `script_argument` | 原样输出，但拒绝 NUL | `https://YOUR-TARGET-HOST` |

完整 URL 求值后必须是绝对 HTTP(S) URL、包含主机、且不包含 userinfo。Header 不得包含换行或空字节，避免头注入。

## 4. 变量目录

### 4.1 系统

| Token | 类型 | 说明 | 缓存 |
| --- | --- | --- | --- |
| `{system.app.name}` | string | 应用名称，当前为 `Apace`。 | 实时 |
| `{system.app.version}` | string | 当前应用版本。 | 实时 |
| `{system.app.uptime_seconds}` | number | 本次启动后的运行秒数，单位秒。 | TTL 5 秒 |
| `{system.time.utc}` | string | 当前 UTC 时间，RFC 3339。 | 实时 |
| `{system.os}` | string | `GOOS`，例如 `darwin`。 | 实时 |
| `{system.arch}` | string | `GOARCH`，例如 `arm64`。 | 实时 |

### 4.2 服务

| Token | 类型 | 说明 | 缓存 |
| --- | --- | --- | --- |
| `{service.api.state}` | string | REST API 运行状态。 | 实时 |
| `{service.mcp.state}` | string | MCP 运行状态。 | 实时 |
| `{service.tunnels.total}` | number | 已配置隧道总数，单位个。 | TTL 5 秒 |
| `{service.tunnels.online}` | number | 至少一条路由在线的隧道数，单位个。 | TTL 5 秒 |
| `{service.health.state}` | string | 应用整体健康：`HEALTHY`、`DEGRADED` 或 `UNAVAILABLE`。 | TTL 5 秒 |
| `{service.health.summary}` | string | 应用整体健康摘要。 | TTL 5 秒 |

### 4.3 隧道

隧道变量需要 `tunnelId` 或 Webhook 事件上下文。未运行、未检查等状态通过空值、零值或明确状态表达。

| Token | 类型 | 说明 |
| --- | --- | --- |
| `{tunnel.id}` | string | 隧道 ID。 |
| `{tunnel.name}` | string | 隧道名称。 |
| `{tunnel.provider}` | string | 首选服务商。 |
| `{tunnel.local_url}` | string | 本地目标地址。 |
| `{tunnel.state}` | string | 当前路由状态；无运行时为 `STOPPED`。 |
| `{tunnel.url}` | string | 当前公网 HTTP(S) 地址；无地址时为空。 |
| `{tunnel.run.id}` | string | 当前运行 ID。 |
| `{tunnel.run.started_at}` | string | 运行开始时间，RFC 3339。 |
| `{tunnel.run.ended_at}` | string | 运行结束时间；未结束时为空。 |
| `{tunnel.run.error}` | string | 最近一次运行错误；成功时为空。 |

### 4.4 健康与结果

| Token | 类型 | 说明 |
| --- | --- | --- |
| `{health.score}` | number | 健康分数，单位分；无运行时为 `0`。 |
| `{health.state}` | string | `HEALTHY`、`USABLE`、`DEGRADED`、`STOPPED` 或 `UNKNOWN`。 |
| `{health.latency_ms}` | number | 最近一次公网检查延迟，单位毫秒。 |
| `{health.local_reachable}` | boolean | 本地目标是否可达。 |
| `{health.public_reachable}` | boolean | 公网入口是否可达。 |
| `{health.checked_at}` | string | 最近检查时间；未检查时返回错误。 |
| `{tunnel.result.status}` | string | 面向通知的状态：`ONLINE`、`DEGRADED`、`ERROR`、`STOPPED` 等。 |
| `{tunnel.result.summary}` | string | 面向通知的单行摘要，含状态、URL、健康状态、得分和错误。 |

### 4.5 事件

事件变量仅在 Webhook 渲染期间可用。

| Token | 类型 | 说明 |
| --- | --- | --- |
| `{event.id}` | string | 当前事件 ID。 |
| `{event.type}` | string | 事件类型，例如 `tunnel.url.changed`。 |
| `{event.occurred_at}` | string | 事件发生时间，RFC 3339。 |
| `{event.run_id}` | string | 关联运行 ID；可能为空。 |

## 5. 缓存

注册表支持三种缓存策略：

- `none`：每次渲染都解析。默认策略。
- `ttl`：在 TTL 内复用值。当前系统运行时长、隧道计数和整体健康使用 5 秒 TTL。
- `snapshot`：在当前渲染快照内复用。预留给后续关联变量组。

同一变量的并发解析使用单飞机制，避免缓存未命中时重复访问存储。Provider 默认超时 5 秒，并发解析上限 16。隧道上下文变量不进入跨隧道全局缓存。

## 6. 限制与错误

| 限制 | 上限 |
| --- | --- |
| 模板大小 | 32 KiB |
| 输出大小 | 64 KiB |
| 单模板 token 数 | 64 |
| 单 token 键长度 | 128 bytes |
| 依赖深度 | 16 |

主要错误码：

| 错误码 | 含义 |
| --- | --- |
| `MALFORMED_TEMPLATE` | 未闭合 token、非法键或字面量花括号未转义。 |
| `UNKNOWN_VARIABLE` | 变量未注册。 |
| `VARIABLE_UNAVAILABLE` | Provider 解析失败。 |
| `INVALID_VARIABLE_VALUE` | 值不符合声明类型。 |
| `VARIABLE_CYCLE` | 变量依赖形成环。 |
| `RESOLUTION_LIMIT_EXCEEDED` | 超过依赖深度。 |
| `INVALID_DESTINATION` | URL、JSON、Header 等目标编码校验失败。 |
| `OUTPUT_LIMIT_EXCEEDED` | 输出超过 64 KiB。 |
| `PROVIDER_TIMEOUT` | Provider 超过解析超时。 |

## 7. API 预览

列目录：

```http
GET /api/v1/variables
Authorization: Bearer <token>
```

预览模板：

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/variables/previews \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "tunnelId": "019ab8c6-5e20-7a61-9db4-0ac5ba6d0a58",
    "template": "https://YOUR-WEBHOOK-HOST/hook?tunnel={tunnel.name}",
    "destination": "url"
  }'
```

响应包含 `output` 和逐 token 的 `traces`。预览会遮蔽敏感值，但不会泄露变量目录中隐藏的 Provider。
