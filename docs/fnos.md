# 飞牛 fnOS 打包与隔离设计

发布流水线把飞牛 fnOS 作为独立构建目标：可复用的 `reusable-fnos-build.yml` 在原生 x86_64 与 aarch64 runner 上构建前端、运行默认与 `fnos` 标签测试并编译两个静态服务二进制；`fnos-debug.yml` 只生成无签名调试包；`release.yml` 的 `package-fnos` 在受保护环境中用官方 `fnpack` 合成并签名一个 `platform=all` 的正式 FPK。macOS、Windows、Linux 桌面版、Docker 与普通 Web 构建仍使用原有的默认构建路径。

## 产物与架构

- 正式签名版（GitHub Release）：`apace_<version>_fnos_all.fpk` 与配套的 `apace_<version>_fnos_all.fpk.sha256`
- 无签名调试版（仅 Actions 调试产物）：`apace_<version>-<run_number>_fnos_all-unsigned.fpk` 与配套的 `.fpk.sha256`
- 版本号规则：fnpack 只接受 `x.y.z` 或 `x.y.z-<整数>`。`VERSION` 本身符合时直接使用；带非数字预发布后缀（例如 `x.y.z-rc1`）时，正式与调试构建都映射为 `x.y.z-<run_number>`。GitHub Release 下载向导中的 fnOS 链接使用映射后的版本。
- 单个 FPK 同时携带 `apace-fnos-x86`（x86_64）与 `apace-fnos-arm`（aarch64），manifest 的 `platform=all`，`os_min_version=1.1.3100`（统一网关所需最低版本）。`cmd/main` 按 `TRIM_SYS_ARCH`（回退 `uname -m`）选择实际启动的二进制。
- 两个服务二进制都以 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64|arm64 -tags fnos` 编译，是静态 ELF：SQLite 使用纯 Go 驱动，不依赖 fnOS 宿主的 glibc 版本。打包脚本用 `file` 检查 ELF 架构与 `statically linked`，与默认 Linux 桌面/AppImage 的 CGO 构建完全分离。
- 作者与发布者统一为 `XiGeMaX`，链接统一为 `https://github.com/XiGeMaX/Apace`：manifest 写入 `maintainer` / `maintainer_url` 与 `distributor` / `distributor_url`。
- 打包脚本在暂存阶段把当前 `brand/logo/exports/app-icons/apace-256.png` 注入包图标 `ICON.PNG`、`ICON_256.PNG` 与入口图标 `app/ui/images/icon_64.png`、`icon_256.png`，确保新旧构建都使用同一份最新品牌图标；`icon_64.png` 保留文件名以匹配入口配置的 `{0}` 占位，内容仍为 256 x 256。

## 构建隔离

飞牛运行时全部位于 `//go:build fnos` 文件中，默认 `go build ./...` 与 `go test ./...` 不会编译它们。macOS、Windows、Linux 自身的差异也分别放在对应 OS 文件或平台构建标签中，不会与 fnOS 或彼此混入同一构建图：

- `cmd/apace-fnos`：独立服务入口，支持 `serve`、`lifecycle start|stop|status` 与 `version`，不依赖 Wails、GTK 或桌面打包依赖。
- `internal/fnos`：`TRIM_*` 路径解析、Unix Socket 监听、网关边界、进程生命周期与 Socket 清理。
- `internal/webui` 只提供跨平台通用的 `Handler()`，不包含 fnOS 分支。`/app/apace` 前缀检查、`/api` 与 `/mcp` 屏蔽、iframe 响应头改写、`X-Trim-*` 剥离和转发 authority 转换全部位于 `internal/fnos/gateway.go`，只随 `fnos` 标签编译。
- 前端不需要第二份构建：`frontend/index.html` 的图标与 `frontend/app/app.js` 的 `ui-api/rpc`、`ui-api/events`、`ui-api/info` 均使用相对路径。页面挂在 `/` 或 `/app/apace/` 时解析结果分别落在对应前缀下；`frontend/tests/rules.test.mjs` 会拒绝新增根绝对路径。

`.github/scripts/check-platform-isolation.sh` 是可重复执行的隔离门槛：`go-default` 证明默认依赖图不含 fnOS 包，`go-darwin`、`go-windows`、`go-linux` 证明每个 OS 只编译自己的 `paths_*`、`menu_*`、`options_*` 与可执行文件名实现，`web-portable` 检查相对路径产物。`reusable-fnos-build.yml` 的 `frontend` 任务运行这五项检查，再确认 `-tags fnos` 可以列出两个包，然后构建默认 `apace-web`、运行默认与带标签测试及 `vet`；`binary` 矩阵在原生 x86_64 / aarch64 runner 上编译并上传二进制。发布工作流的 `validate` 运行 `check-platform-isolation.sh all`，各平台桌面产物仍由各自 runner 独立构建和校验。

## 运行架构与网关

### 数据与目录

| 用途 | 位置 |
| --- | --- |
| 持久数据（`apace.db`、日志、cores、static、`api-token`、`mcp-token`、`webhook.key`） | `${TRIM_PKGHOME}/data`（`APACE_DATA_DIR` 语义相同） |
| 服务日志与 PID 文件 | `${TRIM_PKGVAR}/apace.log`、`${TRIM_PKGVAR}/apace.pid` |
| 网关 Socket | `${TRIM_APPDEST}/app.sock`（权限 0660） |
| 配置目录与临时目录 | `${TRIM_PKGETC}`、`${TRIM_PKGTMP}`（由生命周期脚本创建，当前不写入应用配置） |

数据目录是 fnOS profile 私有的：与桌面、Docker 的数据库和密钥互不共享，切换 profile 需要按“数据、备份与恢复”流程使用原密钥导出/导入，不能直接复制数据库。

### 统一网关

默认且唯一对浏览器开放的入口是 Unix Socket `${TRIM_APPDEST}/app.sock`；Apace 在 fnOS 上不创建任何 TCP Web 监听。`app/ui/config` 声明：

- 入口 `apace.main`，类型 `iframe`，`gatewayPrefix=/app/apace`，`gatewaySocket=app.sock`，`url=/app/apace`，`allUsers=true`。
- `/app/apace` 重定向到 `/app/apace/`；前缀之外的请求返回 404。
- 网关前缀下提供静态页面与资源、`/app/apace/healthz`、`/app/apace/ui-api/info`、`/app/apace/ui-api/rpc`、`/app/apace/ui-api/events`。
- `/app/apace/api`、`/app/apace/api/...`、`/app/apace/mcp`、`/app/apace/mcp/...` 一律返回 404。Apace 的回环 REST/MCP 监听仍按共享设置只在回环地址启动，不通过 fnOS 网关代理，也不从局域网暴露。
- 网关模式下 CSP 使用 `frame-ancestors 'self'`，`X-Frame-Options: SAMEORIGIN`，允许飞牛 WebUI 在同源 iframe 中加载；默认 Web/桌面测试仍为 `frame-ancestors 'none'` 与 `DENY`。
- RPC 与事件流继续要求同源。共享 `internal/webui` 始终保持严格的 `Origin == Host` 校验，不读取转发头。飞牛网关用 `$host` 转发时会丢失非默认访问端口，并且当前会把 HTTPS 访问的 `X-Forwarded-Proto` 报成 `http`；适配器因此不信任该协议头，而是在浏览器通过 `Sec-Fetch-Site: same-origin` 证明当前请求确实同源时直接恢复 `Origin` authority，或在不带该元数据时仅允许主机名一致、端口被网关省略且请求带有受跨站预检保护的 `X-Apace-UI: 1` RPC。明确的冲突主机、端口或缺少同源证据时不会放宽，伪造头无法仅凭自身恢复 authority，`Origin: null` 也继续被拒绝。
- 来自飞牛网关的 `X-Trim-Userid`、`X-Trim-Username`、`X-Trim-Isadmin` 在适配器边缘全部移除，不进入共享处理器。Apace 是单工作区、无应用账户的产品：网关负责 NAS 登录态与访问控制，应用内没有 fnOS 用户映射、改密、PIN 恢复或按用户隔离；这是能力边界，不是缺失实现。
- SSE（`/ui-api/events`）是实时刷新通道；前端已内置 3 秒轮询兜底，因此即使网关或中间层缓冲事件流，隧道状态与日志仍可更新。真实网关对 SSE 的行为需要在设备上验收。

### 外部依赖

Cloudflare Quick Tunnel 需要 `cloudflared`：共享核心会探测 `PATH` 并支持在应用内安装/回滚 core；fnOS 优先使用 `${TRIM_PKGHOME}/data/cores`，若该目录不可执行则自动回退到 `${TRIM_PKGVAR}/cores` 或 `${TRIM_APPDEST}/cores`。安装包先在临时目录实际执行 `cloudflared version` 验证架构与权限，通过后再原子替换正式文件。fnOS 包不额外内嵌该二进制，首次使用需要 NAS 可访问外网，缺失时由服务商检查返回可诊断状态。localtunnel、Serveo、localhost.run 与 srv.us 由共享核心在进程内通过 HTTP/SSH 实现，不依赖 Node.js、Python 或系统 `ssh` 命令。

## 生命周期与卸载

- `cmd/main` 按架构找到 `apace-fnos-x86` 或 `apace-fnos-arm`，把 `start` / `stop` / `status` 交给 `lifecycle` 子命令。
- `lifecycle start` 与 `stop` 通过 `${TRIM_PKGVAR}/.lifecycle.lock` 串行执行。启动时若 PID 对应进程匹配但网关健康检查失败会重启；还会扫描同一应用用户的残留 `serve` 进程并清理，避免升级或异常退出后出现双实例。新进程以 `Setsid` 启动自身 `serve`，将输出写入 `${TRIM_PKGVAR}/apace.log`，把 PID、进程启动 ticks 和二进制名写入 `${TRIM_PKGVAR}/apace.pid`，并在 15 秒内轮询 Unix Socket 上的 `/app/apace/healthz` 直到返回 200。子进程提前退出或超时会返回可诊断错误并清理 PID 文件。
- 进程身份以 PID、`/proc/<pid>/stat` 启动 ticks、应用 UID 和 `/proc/<pid>/cmdline` 中的二进制名 + `serve` 参数确认，不再要求 `/proc/<pid>/exe` 等于升级后的当前路径，因此升级后仍能正确查询和停止旧进程，也不会因 PID 复用或同名进程误杀。应用 UID 只接受包用户（`TRIM_UID`，或由 `TRIM_RUN_USERNAME` / `TRIM_USERNAME` 解析出的非 root 账户），root 拥有的进程永远不会被识别或停止。流程先 `SIGTERM`，12 秒后仍未退出才 `SIGKILL`；重复 `stop` 幂等。服务退出时只在 Socket inode 仍属于自己时删除网关 Socket，避免旧实例退出时删掉新实例的 Socket。
- `lifecycle status` 运行中返回 `0`，未运行返回 `3`，无法定位可执行文件等错误返回 `1`。
- 服务与 `lifecycle start` 明确拒绝以 root 运行；`cmd/main` 与全部进程入口都设置 `umask 077`，新建目录为 `0700`、数据库以及 Token/密钥文件为 `0600`。`install_init` 校验五类 `TRIM_*` 目录；`install_callback` 以 `0700` 创建配置、运行、临时、用户目录与 `${TRIM_PKGHOME}/data`。若 fnOS 以 root 执行安装/升级回调，只允许把已有目录递归交还给 `TRIM_UID` / `TRIM_GID`（或 `TRIM_USERNAME` / `TRIM_GROUPNAME`）对应的非 root 包用户，目标为 root 或无法解析包用户时直接失败，避免遗留 root 所有权。
- `TRIM_APPDEST` 指向已安装的 `target`，其中包含应用 `app/` 载荷但不包含生命周期脚本；脚本必须调用 `${TRIM_APPDEST}/apace-fnos-x86` 或 `${TRIM_APPDEST}/apace-fnos-arm`，不能假定 `${TRIM_APPDEST}/cmd/main` 存在。已发布的旧版脚本存在这一错误路径，因此新包 `upgrade_init` 在停止服务后会临时写入带标记的 `target/cmd/main` 兼容桥，让覆盖升级随后执行的旧版 `uninstall_init` 仍能调用新包生命周期；新包 `upgrade_callback` 完成后再移除该桥。
- `upgrade_init` 在替换文件前先修复已有数据所有权，并优先使用临时解压包内自带的新生命周期二进制停止旧实例，因此不会受旧版本 `stop` 实现缺陷影响；只有新包二进制不可执行时才回退已安装的架构二进制。`upgrade_callback` 再用新版本生命周期入口清理一次残留实例，随后重新确认目录与所有权；数据库迁移属于共享核心，随 `serve` 启动按版本执行，升级不得覆盖已有数据。
- `uninstall_init` 在升级期间若检测到 `upgrade_init` 写入的兼容桥，则优先通过桥调用新包生命周期；否则和新包 `upgrade_callback` 一样直接定位已安装的架构二进制执行 `stop`，避免 `cmd/main` 缺失或覆盖安装中途目录状态导致误报。缺失任何可用生命周期入口都会中止操作，不会在无法确认服务已停止时继续替换文件。服务确认停止后，残留 Socket 清理失败不再被误判为停止失败。
- 应用异常退出时仍在 `QUEUED` / `RUNNING` 的异步核心任务会在下次启动统一标记为 `FAILED`，错误说明为应用退出导致中断；前端等待并轮询任务结果，只有 `SUCCEEDED` 才显示完成，失败或中断会展示具体原因，不再把“已开始”误当成“已更新”。
- 卸载向导 `wizard/uninstall` 默认“保留数据”。`uninstall_init` 先停止服务，再把 `keep` / `delete` 选择写入 `${TRIM_PKGVAR}/uninstall-choice`；`uninstall_callback` 只有在明确选择删除、且 PID 文件中的服务进程确实不在运行时，才删除 `${TRIM_PKGHOME}/data` 与 `${TRIM_PKGVAR}` 下的 `apace.pid`、`apace.log`、`uninstall-choice`。新版本的升级流程固定按 `keep` 处理，不会删除已有数据；旧版本在无卸载向导变量的覆盖升级中同样默认写入 `keep`。其它情况一律保留数据。

## 签名与发布

### 工作流拆分

| 工作流 | 触发范围 | 权限与密钥 | 产物 |
| --- | --- | --- | --- |
| `.github/workflows/fnos-debug.yml` | `pull_request`、`push` 到 `main`、`workflow_dispatch` | `contents: read`，不引用任何签名 Secret | 复用构建后调用 `package-fnos.sh --unsigned`，上传 `fnos-debug-unsigned-<run_id>` 调试 artifact |
| `.github/workflows/release.yml` | `v*` 版本标签 | 普通任务只读；`package-fnos` 使用 `environment: fnos-signing` 的环境级 Secrets | macOS、Windows、Linux 与 fnOS 分别由独立 job 构建校验；签名 FPK 与 `.fpk.sha256` 由 `release-fnos` artifact 进入 `publish` |
| `.github/workflows/reusable-fnos-build.yml` | 上述两个工作流通过 `workflow_call` 调用 | `contents: read`，不接触签名材料 | 同一份前端产物、静态 x86/ARM 服务二进制、默认与 `fnos` 标签测试结果 |

PR 与分支调试包不会读取签名材料，不会上传到 GitHub Release，也不会用于应用商店上架；Release 工作流只接受带证书签名的正式 FPK，缺少签名材料或出现未签名包时直接失败，不会退回未签名包。

### 环境与 Secrets

在 GitHub 仓库中创建 Environment `fnos-signing`，为它配置必需评审与部署标签规则（至少限制到 `v*` 标签），然后在该 Environment 中添加环境级 Secrets：

- `FNOS_SIGNING_KEY_B64`：fnpack 开发者私钥 `developer.key` 的 Base64 文本。
- `FNOS_SIGNING_CERT_B64`：对应开发者证书 `developer.crt` 的 Base64 文本。

两个 Secret 必须成套配置在 Environment Secrets 中，不要放到仓库变量或普通仓库 Secrets。签名步骤会：

1. 以 `umask 077` 在 `${RUNNER_TEMP}` 下创建随机临时目录，使用 `base64 --decode` 写入 `developer.key` 与 `developer.crt`，权限设为 `0600`。
2. 立即 `unset` 两个 Base64 环境变量，只把受保护的临时文件路径交给 `package-fnos.sh`。
3. 用 `trap` 在步骤结束时删除整个临时目录；脚本调用 `fnpack` 时也会移除相关环境变量。

私钥、证书 Secret、Base64 原文与完整环境变量不会被打印或归档。若私钥或证书泄露、失效或注销，应立即停用签名工作流，在 fnOS 开发者中心注销旧证书，重新签发并更新 Environment Secrets。

### fnpack 与产物规则

- `fnos-debug.yml` 与 `release.yml` 都从官方地址下载固定版本的 `fnpack 1.3.4`（Linux amd64），并用工作流中固定的 SHA-256 校验；不使用 `latest`。
- `.github/scripts/package-fnos.sh` 会执行 `fnpack --help`、`fnpack cert --help`、`fnpack build --help` 兼容检查，再校验两个静态 ELF 的架构、manifest 字段（`appname=apace`、`version`、`platform=all`、`os_min_version=1.1.3100`、`checkport=false`、`ctl_stop=true`、`desktop_uidir=ui`、`desktop_applaunchname=apace.main`）、入口配置、`run-as=package` 权限与全部图标尺寸。
- 无签名模式显式使用 `--nosign`，签名模式必须同时提供 `--key-file` 与 `--cert-file`，不会隐式切换模式。
- 脚本只接受唯一一个 FPK 输出，生成 `<fpk>.sha256`（内容为最终 FPK 原始字节的 SHA-256），并在目标文件或校验和文件已存在时直接失败，不静默覆盖。
- `release.yml` 的 `publish` 会拒绝包含 `-unsigned` 的发布包，要求恰好一个签名 FPK 与一个 `.fpk.sha256`，校验 sidecar 后再生成汇总 `SHA256SUMS`；汇总文件不包含 `.fpk.sha256` 本身。
- GitHub Release 正文由 `.github/release-notes/download-guide.md` 渲染：Windows、macOS、Linux、飞牛 fnOS 与 Docker 的下载入口按实际标签、`VERSION` 与 `FNOS_VERSION` 生成，其后拼接 GitHub 自动生成的“本版变更”。重新运行同一标签的发布时，也会按同一模板刷新 Release 说明。
- 同一已发布版本不会用新构建覆盖：GitHub Release 创建遇到已存在的标签 release 会失败；需要修正代码或签名材料时应发布新版本。最终签名 FPK 仍必须在目标 fnOS 版本与架构上重新安装复测，构建成功不能替代真机验证。

## 验证状态

已在本地完成以下验证：

- `go test ./...`、`go test -race -tags purego ./...`、`go test -tags fnos ./internal/fnos ./internal/webui ./cmd/apace-fnos`、对应 `go vet` 通过；`pnpm --dir frontend build` 与 20 项前端静态测试通过。
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64|arm64 go build -tags fnos ./cmd/apace-fnos` 生成两份静态 ELF，`file` 确认为 x86-64 / aarch64 且 `statically linked`。
- `bash .github/scripts/check-platform-isolation.sh all` 通过，证明默认依赖图、macOS / Windows / Linux 源文件选择以及可移植前端产物互相隔离。
- macOS 的 `amd64` / `arm64`、Windows 的 `386` / `amd64` / `arm64` 与 Linux `amd64` 桌面入口按目标 OS 交叉编译通过；Windows PE 校验确认对应架构和 `.rsrc` 图标资源 section。Linux 的真实 GTK/WebKitGTK 原生打包仍由对应 Linux runner 验证。
- 在本机以 `-tags fnos` 启动 `serve` 并对 Unix Socket 做冒烟：`/app/apace` 返回 308 到 `/app/apace/`、`/app/apace/healthz`、`ui-api/info` 与静态资源返回 200，响应头为 `frame-ancestors 'self'` 与 `X-Frame-Options: SAMEORIGIN`；前缀外路径、`/app/apace/api/v1/...` 与 `/app/apace/mcp` 返回 404；伪造 `Origin` 的 RPC 返回 403，飞牛网关丢失自定义端口的 authority 在同源浏览器证据下可恢复，明确的冲突主机、端口或缺少同源证据时仍返回 403。
- `internal/fnos` 测试覆盖进程启动 ticks/命令行解析、升级前后路径变化与运行用户识别、root 进程拒绝、可执行目录回退、Socket inode 保护、停止后残留 Socket 清理失败的非致命处理，以及升级脚本优先调用新包生命周期、旧版 `TRIM_APPDEST/cmd/main` 卸载路径的兼容桥和升级期间数据保留。
- 使用本机 `fnpack 1.3.3` 成功生成无签名调试 FPK，校验和通过；解包后确认 manifest 字段、两个架构的二进制、`ui/config`、`ui/images`、`cmd/*`、`config/*` 与 `wizard/uninstall` 均在包内。
- 目标工作流 YAML 可解析，`actionlint`、`shellcheck -S warning` 与全部生命周期脚本的 `bash -n` 通过。

以下项目仍需在真实环境补验：

- 真实飞牛设备（fnOS 1.1.3100 及以上，x86_64 与 ARM64）上的安装、统一网关打开、iframe 加载、同源 RPC、SSE 或轮询刷新、Cloudflare 隧道、停止、升级、卸载，以及保留 / 删除两种卸载向导路径。
- GitHub Actions 上的 `reusable-fnos-build.yml` / `fnos-debug.yml` 实际运行（本地没有触发远端 workflow）。
- 配置真实开发者证书后，验证签名 FPK 的安装与 fnOS 应用中心验收（当前环境没有设备与证书）。

在这些验证完成前，应把 fnOS 支持视为“已具备构建与打包流程、待真机验收”，不要对用户宣称已完成设备验证或已上架。
