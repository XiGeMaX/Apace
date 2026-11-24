# Webhook 投递规范

Apace 为每条隧道提供独立 Webhook 订阅。系统状态、隧道状态、公网地址、健康检查、日志和运行结束事件都可以异步推送到外部端点。

## 1. 运行模型

- 全局设置控制所有投递；关闭后不再领取新投递。
- 每条隧道可配置多个订阅，每个订阅独立选择事件、URL、JSON 正文、Header 和签名密钥。
- 投递采用至少一次语义。断线、超时、5xx、408 和 429 会重试。
- 同一事件对同一订阅由 `(webhook_id, event_id)` 唯一约束去重。
- 重试不是 FIFO；不同事件可能并发投递，端点应按事件时间或事件 ID 实现自己的排序。
- 重试复用入队时冻结的 URL、Header 和正文快照。变量后续变化不会改变已排队投递。

## 2. 事件目录

| 事件 | 触发条件 |
| --- | --- |
| `tunnel.log.created` | 隧道产生结构化运行日志。 |
| `tunnel.state.changed` | 运行状态发生变化，例如 `STARTING` 到 `ONLINE`。 |
| `tunnel.health.changed` | 每次健康检查产生新结果。 |
| `tunnel.url.changed` | 获得公网地址或地址变化。 |
| `tunnel.run.ended` | 一次运行结束。 |
| `webhook.test.requested` | 设置界面主动发送测试事件。 |

事件信封：

```json
{
  "id": "019ab8c6-5e20-7a61-9db4-0ac5ba6d0a58",
  "type": "tunnel.url.changed",
  "schemaVersion": "1",
  "occurredAt": "2026-11-24T08:30:00Z",
  "tunnelId": "019ab8c6-4c7c-78be-a5bb-18e54e4be7b3",
  "providerId": "cloudflare",
  "runId": "019ab8c6-5d85-7c0b-b53f-71f39380e8da",
  "data": {
    "run": {
      "publicUrl": "https://example.trycloudflare.com"
    },
    "previousUrl": ""
  }
}
```

未自定义正文时，Apace 发送完整事件信封。自定义正文必须是求值后的有效 JSON；JSON 结构花括号在模板中使用 `{{` 和 `}}` 转义。

## 3. 全局设置

| 字段 | 默认值 | 范围 | 说明 |
| --- | --- | --- | --- |
| `enabled` | `false` | boolean | 全局投递开关。 |
| `timeoutSeconds` | `10` | 1-60 | 单次 HTTP 请求超时。 |
| `maxAttempts` | `8` | 1-20 | 包含首次尝试的最大次数。 |
| `retryBaseSeconds` | `300` | 1-86400 | 指数退避基础延迟。 |
| `failureThreshold` | `8` | 1-100 | 连续终态失败达到阈值后自动停用订阅。 |
| `maxConcurrency` | `4` | 1-32 | 本地并发投递上限。 |
| `userAgent` | `Apace-Webhooks/1` | 1-128 bytes | 未自定义 `User-Agent` 时使用。 |

## 4. 订阅字段

- `name`：1-80 字符。
- `state`：`ACTIVE`、`PAUSED`、`DISABLED`。API 只能主动设置 `ACTIVE` 或 `PAUSED`；`DISABLED` 由连续失败触发，可手动重新启用。
- `urlTemplate`：1-4096 bytes，支持运行时变量。
- `bodyTemplate`：可选 JSON 模板。
- `headers`：最多 50 个自定义 Header。`Host`、`Content-Length`、`Connection`、`Transfer-Encoding` 和 Standard Webhooks 签名头由 Apace 管理。
- `eventTypes`：至少一个事件；空数组在创建时会展开为完整事件目录。
- `allowPrivateTargets`：允许访问回环、私有或内网目标。默认关闭。
- `version`：乐观并发版本。更新时必须回传当前版本。

创建或轮换密钥时，API 只在该次响应返回一次 `signingSecret`。之后只返回 `signingSecretMasked`。`Authorization`、`Cookie`、`Proxy-Authorization`、含 `token`、`secret` 或 `api-key` 的 Header 在 API 与日志展示中会被遮蔽。

## 5. 签名

请求使用 Standard Webhooks 兼容头：

```http
webhook-id: 019ab8c6-5e20-7a61-9db4-0ac5ba6d0a58
webhook-timestamp: 1790315400
webhook-signature: v1,<base64-hmac-sha256>
```

签名输入：

```text
{webhook-id}.{webhook-timestamp}.{raw-body}
```

密钥格式为 `whsec_<base64>`。验证时先移除 `whsec_`，Base64 解码得到 HMAC key，再计算 HMAC-SHA256 并 Base64 编码。

Node.js 示例：

```js
import crypto from "node:crypto";

export function verifyApaceWebhook(rawBody, headers, secret) {
  const id = headers["webhook-id"];
  const timestamp = headers["webhook-timestamp"];
  const signature = headers["webhook-signature"];
  if (!id || !timestamp || !signature) return false;

  const age = Math.abs(Date.now() / 1000 - Number(timestamp));
  if (!Number.isFinite(age) || age > 300) return false;

  const key = Buffer.from(secret.replace(/^whsec_/, ""), "base64");
  const expected = crypto
    .createHmac("sha256", key)
    .update(`${id}.${timestamp}.${rawBody}`)
    .digest("base64");

  const provided = signature.split(" ").find((part) => part.startsWith("v1,"))?.slice(3);
  if (!provided) return false;
  return crypto.timingSafeEqual(Buffer.from(expected), Buffer.from(provided));
}
```

端点应使用原始请求体计算签名，不要先解析再重新序列化 JSON。

## 6. 重试

第 `n` 次重试的基础延迟为：

```text
retryBaseSeconds * 2^(attempt-1)
```

实际等待加入 0.8-1.2 抖动，抖动后的单次等待上限为 24 小时。服务端返回合法 `Retry-After` 时优先使用该值，同样限制在 24 小时内。

重试行为：

| 结果 | 行为 |
| --- | --- |
| HTTP 2xx | 成功，清零连续失败计数。 |
| HTTP 408、429、5xx | 重试，直到达到 `maxAttempts`。 |
| 其他 HTTP 4xx | 直接进入失败，不继续重试。 |
| DNS、连接、TLS、请求超时 | 重试。 |
| 模板、URL 或目标校验失败 | 生成失败投递记录，不发送。 |

重试使用相同 `webhook-id`，但每次发送会生成新的 `webhook-timestamp` 和对应签名。接收方应按 `webhook-id` 去重。

## 7. SSRF 与重定向

- 公共目标必须使用 HTTPS。
- 默认拒绝回环、私有、链路本地、多播和未指定地址。
- 启用 `allowPrivateTargets` 后，只应对可信内网端点开放。
- 入队时解析 DNS，建立连接时再次解析并校验，降低 DNS 重绑定风险。
- HTTP 代理环境变量不会被 Webhook 客户端使用。
- 最多跟随 5 次重定向，重定向必须保留 POST，且不得从 HTTPS 降级到 HTTP。
- 每个重定向目标都会重新执行地址校验。

## 8. 投递记录与重放

投递状态：

- `PENDING`：已入队，等待领取。
- `RETRYING`：已尝试，等待下一次。
- `SUCCEEDED`：收到 2xx。
- `FAILED`：达到次数上限、遇到不可重试 4xx，或冻结请求无法发送。

投递记录保存请求 URL、遮蔽后的请求 Header、请求正文、响应状态、截断后的响应正文（最多 4 KiB）、错误和尝试次数。

手动重放不会复用原 `webhook-id`。Apace 重新求值当前有效订阅模板，生成新事件 ID 和新投递。

## 9. REST API

启用全局投递：

```bash
curl -sS \
  -X PATCH http://127.0.0.1:17890/api/v1/webhook-settings \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data '{"enabled":true,"timeoutSeconds":10,"maxAttempts":8}'
```

创建订阅：

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/tunnels/$TUNNEL_ID/webhooks \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: create-ops-webhook" \
  --data '{
    "name": "Ops hook",
    "urlTemplate": "https://hooks.example.com/apace?tunnel={tunnel.name}",
    "bodyTemplate": "{{\"event\":\"{event.type}\",\"url\":\"{tunnel.url}\"}}",
    "headers": {"X-Event": "{event.type}"},
    "eventTypes": ["tunnel.url.changed", "tunnel.state.changed"],
    "allowPrivateTargets": false
  }'
```

发送测试事件：

```bash
curl -sS \
  -X POST http://127.0.0.1:17890/api/v1/tunnels/$TUNNEL_ID/webhooks/$WEBHOOK_ID/test-events \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data '{"eventType":"webhook.test.requested"}'
```

查看投递和重放：

```http
GET  /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries
GET  /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries/{deliveryId}
POST /api/v1/tunnels/{tunnelId}/webhooks/{webhookId}/deliveries/{deliveryId}/replays
```

## 10. 故障排查

1. 确认设置页的全局 Webhook 开关已启用。
2. 检查订阅状态是否为 `ACTIVE`。
3. 检查测试事件是否进入投递记录。
4. `422` 通常表示变量、JSON、Header 或 URL 模板不合法。
5. TLS、DNS、超时和 5xx 会显示为 `RETRYING`。
6. 目标为 `127.0.0.1`、私网或 `.local` 时，需要显式允许私有目标。
7. 连续失败达到阈值后订阅变为 `DISABLED`；修复端点后在隧道抽屉中重新启用。
