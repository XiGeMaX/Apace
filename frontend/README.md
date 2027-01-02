# Apace 前端（frontend-kit v2.0.0）

无框架、无打包器、零依赖的单页应用：**静态目录就是产物**。
`kit/` 是套件层（L1–L5，原样拷贝、一行未改），业务全在 `app/`（L6）。

```text
index.html            4 个 .page + 外壳 DOM；脚本顺序即加载顺序
kit/                  frontend-kit v2.0.0 套件（tokens.css / motion.css / motion.js / dots.js / theme.js）
app/tokens-apace.css  L1 项目覆盖层：Apace 调色板（只改值不改名，浅深成对）
app/app.css           L6 业务样式（只用 var(--…) / color-mix；断点只有 @container 640）
app/boot.js           首帧防闪（同步、在 <head>，CSP 不允许内联脚本）
app/icons.js          IC.svg(name) → <svg class="i d">，每个 <path> 都带 pathLength="1"
app/i18n.js           I18N：key = 源语言（中文）原文，英文查表；data-t / data-ta / data-tp
app/qr.js             QR：byte 模式 · 纠错 M · 版本 1–40；本地生成 1080×1350 品牌成品图
app/app.js            window.APP / 状态 / api() / 渲染 / ACT 动作表 / 轮询 / SSE
app/ui.js             L3 外壳 + L4 控件（rail+blob 弹簧、主题三切、Seg、.sw、sheet、confirm、toast、tip、pop）
app/stage.js          画布舞台：10101010101 二进制点阵（3×5 点阵字模）+ 本机→公网 数据管道（KIT.Dots 34000）
app/start.js          KIT.boot()
scripts/build.mjs     构建：拷 index.html / kit/ / app/ / public/ → dist/（给本地资源加 ?v=<VERSION>-<内容哈希>）
scripts/serve.mjs     开发服务器：5173，静态伺服 + 代理 /ui-api、/wails → 127.0.0.1:8080
tests/rules.test.mjs  node --test 静态检查（套件哈希、硬规则、i18n 覆盖、RPC 白名单、QR 黄金摘要）
public/               图标、横排标志与服务商 logo（拷到 dist/ 根）
```

## 契约速查

| 项 | 值 |
| --- | --- |
| `APP.id` | `apace`（与 `app/boot.js` 的 `ID`、`apace.*` 的 kv 前缀一致） |
| `APP.kit` | `2.0.0` |
| 页面 | `0 隧道` · `1 服务商` · `2 运行日志` · `3 设置`（`data-p`） |
| 语言 | `zh-CN` / `en-US`（`apace.lang`，缺省跟系统） |
| 主题 | `light / auto / dark`（`apace.theme`，缺省 0 = light） |
| 数据出入口 | `api(method, ...args)` → `{ ok, code, error, data }`，不抛异常；web 走 `POST /ui-api/rpc`（`X-Apace-UI: 1`），桌面走 Wails runtime `/wails/runtime` |
| 轮询 | `KIT.every(3000, tick)`；web 端 SSE `/ui-api/events` 触发 `refreshSoon()` |
| 画布 | `KIT.Dots(cv, 34000)`，一帧只 `put/flush`，颜色全部 `getComputedStyle(KIT.app)` 现读 |
| 动效档位 | `KIT.startQ()`：弱机 QL1、软渲染 QL2 兜底；`?motion=N` 锁定；`prefers-reduced-motion` → `calm` + QL3 |

## 命令

```bash
pnpm --dir frontend build   # → frontend/dist（Go 用 //go:embed all:dist 内嵌）
pnpm --dir frontend test    # node --test
pnpm --dir frontend dev     # http://127.0.0.1:5173 → 代理到 127.0.0.1:8080
```

改 `kit/` 属于套件层变更：**不要**。需要不同取值就加 `app/*.css` 的覆盖层，
需要不同行为就在 `app/ui.js` / `app/stage.js` 里写。
