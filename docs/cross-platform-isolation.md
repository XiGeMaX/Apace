# Apace 跨平台功能隔离与兼容标准

本文档规定 Apace 新增或修改平台相关功能时必须遵守的边界。目标不是让所有平台拥有完全相同的交互，而是保证某个平台的能力、依赖、身份和交互不会改变其它平台的构建结果、运行行为和数据合同。

本文适用于业务代码、前端、入口程序、构建标签、依赖、配置、存储、打包和发布流水线。文中“必须”是合入与发布的最低要求，“应”是默认做法，偏离时需要说明理由并补充对应测试，“可以”表示实现选择。

## 平台模型

平台隔离以“平台配置”为单位。平台配置是一组稳定、可独立构建和验证的运行条件，不等同于操作系统名称。

当前至少存在以下三类平台配置：

| 平台配置 | 入口与构建 | 运行范围 | 主要职责 |
| --- | --- | --- | --- |
| 默认桌面 | `cmd/apace-desktop`、Wails v3、`production` 与各平台所需标签 | macOS、Windows、Linux 桌面 | 桌面窗口、原生菜单、桌面桥（`/wails/runtime`）、本地回环 REST/MCP、系统集成 |
| 默认服务与 Web | `cmd/apace-web`、默认 Go 构建标签与默认 Web 产物 | 浏览器、Docker、本机无头服务 | 无头 HTTP 服务、浏览器界面、RPC/SSE、回环 REST/MCP 的同源代理 |
| fnOS 统一网关 | `cmd/apace-fnos`、`fnos` 构建标签与同一份 Web 产物 | 飞牛 fnOS 应用 | Unix Socket 网关、`/app/apace` 前缀挂载、iframe 嵌入、进程生命周期与卸载清理 |

桌面、Web、fnOS 是入口或发行形态；macOS、Windows、Linux、`amd64` 和 `arm64` 是操作系统或架构属性。它们可以约束打包和依赖，但不得直接等同于业务能力。例如，“当前是 Linux”不能推出“应启用 fnOS 网关”，必须由明确的 `fnos` 平台配置决定；fnOS 也只是 Web 传输形态的一种，不是另一套业务实现。

Apace 目前没有账户或工作区模型：桌面、Web、Docker 与 fnOS 共用同一个本地工作区，数据以数据目录隔离，而不是以用户身份隔离。fnOS 网关负责在 NAS 边缘校验登录态；Apace 不把 fnOS 用户映射为应用用户，也不声称多用户隔离。任何需要按用户隔离的数据能力都必须先进入共享核心并形成正式合同，不能只在 fnOS 适配器中建立第二套模型。

## 核心约束

所有平台相关改动必须满足以下约束：

1. **共享行为只有一份实现。** 隧道编排、服务商协议、健康检查、Webhook、变量渲染、备份恢复、数据校验、错误语义和存储迁移由共享核心拥有，平台适配层不得复制或改写。
2. **隔离发生在依赖边界。** 平台代码不仅要放在独立文件中，还不能被不包含该平台的构建图导入。默认 `go build ./...` 与 `go test ./...` 不得编译 `internal/fnos` 或 `cmd/apace-fnos`。
3. **能力必须显式声明。** 调用方通过稳定的能力标识判断功能是否支持，不从操作系统、CPU 架构、视口宽度或产品名称猜测。平台差异必须由编译期选择的适配文件或构建标签表达，不能在共享业务包里散落 `runtime.GOOS` 或 `os.Getenv("TRIM_*")` 功能分支。`runtime.GOOS` 只允许用于报告系统属性或查询静态映射表，例如 `system.os` 和 `cloudflareAssetName`。
4. **合同优先于实现。** 平台适配器先实现共享合同，再接入平台入口；共享合同不得因某个平台而改变字段含义。Web API、OpenAPI、MCP 工具、备份格式和错误信封在所有平台保持同一结构。
5. **不支持必须可预测。** 缺少能力时不得静默降级到另一个平台路径，不得伪造成功，也不得部分写入数据。例如 fnOS 网关不代理 `/api` 与 `/mcp`，这些路径必须稳定返回 404，而不是回退到静态页面或暴露到网关。
6. **兼容性必须在边界上证明。** “能够交叉编译”不等于兼容；至少要在目标运行形态上执行合同测试、构建测试或安装验证，见“验证与发布门槛”。
7. **运行身份统一非特权。** 桌面版与 Web 版以当前普通用户运行，Docker 固定使用 `10001:10001`，fnOS 使用包用户 `apace_user:apace_group`（`run-as=package`）。所有入口共用 `internal/runuser` 拒绝 root 或 Windows 提权令牌，并把新文件默认权限收紧为 `077` 的 umask；任何平台都不得以 root/管理员身份运行应用进程或把 root 作为权限问题的默认解法。

## 分层与目录边界

### 共享核心

`internal/app`、`internal/domain`、`internal/store`、`internal/provider`、`internal/health`、`internal/webhook`、`internal/variables`、`internal/staticweb`、`internal/token`、`internal/config`、`internal/api/http`、`internal/uiapi` 与 `internal/webui` 属于共享核心。共享核心只能表达跨平台都成立的概念，不能读取 fnOS 运行时变量、安装目录、Socket 路径或 Wails 桥。

共享核心需要宿主信息时，应由入口把信息作为参数或接口注入。`internal/webui` 只提供通用的 `Handler()`，前缀路由、同源 authority 转换、iframe 响应头、`/api` 与 `/mcp` 屏蔽、`X-Trim-*` 剥离和生命周期、Socket 监听全部留在带 `fnos` 标签的 `internal/fnos` 中，共享 Web 处理器不出现 fnOS 分支。

同一共享接口不得在不同平台返回不同结构。平台差异只能表现为：

- 某个可选能力是否声明为可用；
- 可选字段是否存在；
- 平台适配器实现了哪一项共享合同；
- 错误中携带的稳定能力标识与原因。

### 平台适配器

平台适配器拥有宿主特有行为，例如进程生命周期、Unix Socket、宿主身份头和安装目录解析。适配器可以把外部输入转换为共享类型，但不能把平台概念泄漏给调用方。

当前 `internal/fnos`（路径解析、网关监听、生命周期、`X-Trim-*` 头剥离）与 `cmd/apace-fnos` 属于这一层。桌面操作系统差异同样按编译目标隔离：`internal/config/paths_<os>.go` 提供数据目录，`cmd/apace-desktop/menu_<os>.go` 提供原生菜单，`options_<os>.go` 提供窗口选项，`internal/provider/core/executable_windows.go` 提供 Windows 可执行文件名。每个平台文件只进入对应 OS 的构建图。

fnOS 的 `X-Trim-Userid`、`X-Trim-Username`、`X-Trim-Isadmin` 只能在网关边缘消费并立即移除，不能进入共享处理器。Apace 不读取这三项头做授权，原因见“能力声明合同”；平台令牌、Socket 路径和宿主账户也不得进入共享模型。

### 入口与组装

入口负责选择平台配置并组装实现，包括监听方式、数据位置、静态资源、事件通道和本地接口。`cmd/apace-desktop`、`cmd/apace-web` 与 `cmd/apace-fnos` 属于这一层。

入口可以包含少量启动分支，但每条分支只能接线，不得承载业务规则。构建变体、环境变量和连接方式也应集中到一个启动模块；页面组件不应直接读取平台环境变量来判断业务功能。

### 前端与 Web 外壳

页面、`window.APP` 契约、`frontend/app` 与 `frontend/kit` 继续保持一套实现。桌面桥接、浏览器提示、安装提示和响应式布局可以由外壳适配，但外壳适配只处理交互方式，不决定权限、数据可见性或审计行为。

传输形态与功能能力必须分开：

- 资源与 API 的 URL 形态属于传输形态。`frontend/index.html` 与 `frontend/app/app.js` 中的本地资源和 Web API 一律使用相对路径，使同一份产物既能挂在 `/`，也能挂在 `/app/apace/`。禁止新增 `/ui-api/...`、`/favicon...` 这类根绝对路径。
- 是否支持某个服务商、某个本地接口或某个平台入口属于功能能力，必须由服务端的权威状态和接口合同决定，不能靠前端“有没有显示按钮”或“当前是否在 iframe 里”判断。
- `frontend/app/app.js` 的 `detectBackend()` 只区分 Web 传输与 Wails 桌面桥，这是传输探测，不是功能开关。fnOS 走 Web 传输，因此不需要 fnOS 专用的前端分支或第二份前端构建。

浏览器 User-Agent、`navigator.platform`、触控点和媒体查询可以用于快捷键显示、安装说明和布局，不得用于判断 fnOS、桌面权限或数据能力。

## 桌面操作系统隔离

macOS、Windows 与 Linux 不是共享代码里的运行期开关，而是三条独立编译配置。新增 OS 定制功能时，应先把差异收敛到该 OS 的文件或构建标签，再分别构建和验证：

| 操作系统 | 编译选择 | 平台独有实现 | 发布任务 |
| --- | --- | --- | --- |
| macOS | `GOOS=darwin` | `internal/config/paths_darwin.go`、`cmd/apace-desktop/menu_darwin.go`、`options_darwin.go` | `package-macos`，在 `macos-15` runner 构建并验证 `.dmg` |
| Windows | `GOOS=windows` | `internal/config/paths_windows.go`、`cmd/apace-desktop/menu_windows.go`、`options_windows.go`、`internal/provider/core/executable_windows.go`、`rsrc_windows_*.syso` | `package-windows`，在 `windows-latest` runner 构建并校验 PE 架构与 `.rsrc` |
| Linux | `GOOS=linux` | `internal/config/paths_linux.go`、`cmd/apace-desktop/menu_linux.go`、`options_linux.go` | `package-linux`，在 `ubuntu-24.04` / `ubuntu-24.04-arm` 原生 runner 构建并验证桌面包 |

`*_other.go` 只保证非目标系统仍可编译，不是产品平台，也不能承载某个具体 OS 的功能默认值。macOS 与 Windows 桌面使用 `CGO_ENABLED=0` 和 `-tags "production,purego"`；Linux 桌面使用 `-tags production` 并通过 GTK4/WebKitGTK 的 CGO 依赖构建。任何平台都不允许通过启用其它 OS 的文件来补齐符号，否则会把该平台定制功能带入另一平台。

## 平台代码的放置规则

### Go 构建

- 只为真实操作系统差异编写的文件使用 Go 文件名后缀，例如 `_windows.go`；产品或发行形态差异使用显式构建标签，例如 `fnos`。
- 一个平台包的测试必须带相同构建条件，不能让默认测试依赖仅在该平台存在的符号。`internal/fnos` 内的文件与测试统一带有 `//go:build fnos`。
- 需要在默认构建中保留同名函数时，应为平台配置和默认配置分别提供实现，不应在共享业务函数中层层叠加否定式平台判断。
- 第三方原生库、CGO 绑定和系统 SDK 只能出现在需要它的平台构建图中。共享包新增依赖前，必须确认所有默认目标仍可构建。
- 构建标签用于选择编译进程序的适配器，不代替用户设置、工作区策略或运行时健康状态。
- fnOS 二进制使用 `CGO_ENABLED=0` 静态编译（SQLite 使用纯 Go 驱动），不依赖宿主 glibc 版本；默认 Linux 桌面与 AppImage 仍需要 CGO，两条构建路径互不覆盖。

新增产品或发行标签时，不得只增加一个分支。还必须提供独立入口或明确的组装位置、默认实现、测试命令、构建矩阵和产物说明；`fnos` 的对应说明见 `docs/fnos.md`。

### 前端构建

平台专用前端变体只能在以下情况存在：基路径或静态资源清单不同、需要物理移除某项浏览器资源、宿主注入协议不同。Apace 当前没有这类需求：fnOS 与默认 Web 共用同一份相对路径产物，禁止为了隐藏某个按钮或适配前缀而复制整份前端构建。

新增平台判断应留在 `detectBackend()` 这类传输边界或新的同类适配器中，不得分散到业务组件。前端静态测试 `frontend/tests/rules.test.mjs` 负责守住“资源与 Web API 使用相对路径”的规则。

### 打包与部署

`packaging/`、`.github/scripts/package-fnos.sh` 和 `.github/workflows/` 只负责生成和验证产物，不得成为功能启用逻辑的一部分。安装脚本可以检查架构和宿主版本，但不得通过修改共享配置来模拟某个平台能力。

每个平台配置使用独立的数据路径：

| 平台配置 | 默认数据目录 |
| --- | --- |
| macOS 桌面 | `~/Library/Application Support/Apace` |
| Windows 桌面 | `%APPDATA%\Apace` |
| Linux 桌面与无头服务 | `$XDG_DATA_HOME/Apace` 或 `~/.local/share/Apace` |
| Docker | `APACE_DATA_DIR=/data` |
| fnOS | `${TRIM_PKGHOME}/data` |

桌面发布按操作系统拆分任务、runner 与 artifact：`package-macos` 上传 `release-macos`，`package-windows` 上传 `release-windows`，`package-linux` 按架构上传 `release-linux-*`，`package-fnos` 上传 `release-fnos`。`publish` 只汇总这些独立产物的校验结果，不能在一个 runner 上交叉打包并替代目标平台的签名、媒体文件或安装结构校验。

桌面、fnOS 与 Docker 的 `api-token`、`mcp-token`、`webhook.key` 与 SQLite 数据库不得互相代为解锁或静默迁移。备份文件只有在按文档提供原 profile 的密钥并且数据库格式兼容时才可恢复；仅仅复制 `apace.db` 不代表 profile 可以无缝迁移。

## 能力声明合同

能力是用户可观察、在部分平台不可用的最小功能单位。能力不能用页面、组件或单个路由临时代替，因为同一能力可能同时需要 API、界面、后台任务和错误处理。

“平台是否支持”“当前配置是否启用”“前置条件此刻是否健康”是三个独立事实，不得合并成一个布尔值。对外可以提供汇总后的可用状态，但必须保留原因，调用方不能把用户关闭功能误判为平台不支持。

每项受平台影响的功能必须记录以下信息：

| 字段 | 要求 |
| --- | --- |
| 标识 | 使用稳定、小写、点分命名空间，例如 `ui.desktop_shell`、`api.rest_loopback`；发布后不改名、不复用 |
| 所有者 | 明确由共享核心、服务适配器还是 Web/桌面外壳判断 |
| 使用方 | 列出 API、界面和后台任务；它们消费同一结果 |
| 支持状态 | 明确哪些平台配置支持、禁用或需要前置条件 |
| 不可用原因 | 使用稳定机器码，例如 `platform.unsupported`、`config.disabled`、`prerequisite.missing` |
| 失败合同 | 直接调用时返回的稳定错误与是否产生副作用 |
| 验证位置 | 指向合同测试、适配器测试或真实环境验收 |

当前 Apace 尚未提供统一的“能力清单”HTTP 接口；下表是必须遵守的权威边界，在引入能力接口前由构建矩阵、测试与文档固定，不得由前端自行推断。

| 能力标识 | 所有者 | 支持状态 | 不可用原因与失败合同 | 验证位置 |
| --- | --- | --- | --- | --- |
| `ui.desktop_shell` | 桌面入口 | 仅默认桌面 | 其它配置无此能力，不提供 HTTP 路径 | 桌面发布验证 |
| `ui.web_console` | 共享核心 `webui` + 入口 | 默认 Web、Docker、fnOS 网关 | 纯桌面窗口不启动该服务 | `internal/webui` 测试、Docker 验证、fnOS 真机 |
| `api.rest_loopback` | 共享核心 `uiapi`/`httpapi` | 所有配置按设置启动回环监听；默认 Web/Docker 经同源代理可达 | fnOS 网关不代理 `/api` 与 `/mcp`，网关内请求返回 404；回环监听保持仅本机可达 | `internal/fnos` 网关路由测试、fnOS 验收 |
| `mcp.http_loopback` | 共享核心 `uiapi`/`httpapi` | 同上 | 同上 | 同上 |
| `provider.cloudflare` | 共享核心 `provider` | 所有平台配置 | 需要 `cloudflared` 可用或可安装；缺失时由服务商检查返回可诊断消息，不伪造在线 | `internal/provider` 测试、fnOS 真机 |
| `gateway.fnos` | `internal/fnos` | 仅 fnOS 网关 | 其它配置不监听 Unix Socket，也不读取 `TRIM_*` 或 `X-Trim-*` | `internal/fnos` 标签测试、fnOS 真机 |

几条必须保持的语义：

- fnOS 网关只提供“经飞牛统一网关访问的 Web 控制台”。Apace 没有登录页，因此 fnOS 包不提供独立 TCP Web 监听，也不在网关之外暴露 Web 端口；网关校验登录态后复用系统域名与同源环境。
- fnOS 桌面入口是 iframe：网关配置下响应头使用 `frame-ancestors 'self'` 与 `X-Frame-Options: SAMEORIGIN`；默认 Web 与桌面测试继续使用 `frame-ancestors 'none'` 与 `DENY`。两种形态由入口显式选择，前端不参与判断。
- 网关请求的浏览器可见 authority 由 `X-Forwarded-Host/Proto/Port` 转发。共享 `internal/webui` 始终要求 `Origin == Host`；fnOS 适配器只在转发 authority 与 `Origin` 完全一致时把它转换为请求 `Host`，否则交给共享处理器返回 403。`Origin: null` 仍被拒绝。
- 网关模式下 `X-Trim-*` 头在进入共享处理器前全部移除。Apace 不提供 fnOS 用户映射、当前用户改密或按 fnOS 用户隔离数据的功能；如果未来需要，必须先形成共享账户与权限合同。
- fnOS 网关不代理 REST 与 MCP。Apace 自带的回环 REST/MCP 监听仍由共享设置控制，只监听回环地址，不能通过 fnOS 网关从局域网访问。

## 兼容性规则

### 接口与能力

共享 API（`api/openapi.yaml`）、MCP 工具、启动握手和错误信封都采用向后兼容演进。新增可选字段或新能力标识属于兼容变更；删除字段、复用字段、改变默认值、改变状态码或赋予旧值新含义属于破坏性变更，必须停止并改用新版本合同。

服务端应先提供新字段或能力，客户端随后使用。旧客户端可以忽略新能力，新客户端缺少必需能力时必须停在操作前，不得尝试旧接口来猜测替代实现。

共享接口不因平台而返回不同结构。若某平台需要额外信息，应增加由能力声明的可选载荷，并保持公共字段的含义在所有平台一致。

### 持久化数据

同一产品版本只维护一条共享数据库迁移链（`internal/store/sqlite` 的 goose 迁移）。业务表、字段、约束和索引迁移属于共享存储；平台专有数据只能放在清晰命名且可共存的对象中，其创建和升级也必须进入版本化迁移。

数据语义不得依赖操作系统：

- 日期、时区、排序、标识符、布尔值和空值使用共享表示；
- 面向用户或跨设备传输的路径使用相对路径或不透明标识，不保存绝对宿主路径；
- 换行和编码在写入核心前规范化；
- 宿主路径只在适配器边缘转换，不能写进 API、能力或业务模型。

新版本必须读取上一个稳定版本写入的受支持数据，并用固定夹具验证。降级不默认受支持：旧程序遇到更新的 schema 版本必须明确拒绝打开，不能忽略未知迁移继续写入。备份、恢复与跨平台移动继续遵循现有密钥和离线恢复合同，见 `README.md` 的“数据、备份与恢复”。

### 配置与能力降级

配置必须带有可识别的 schema 或版本策略。新增字段应优先可选。旧读取器可以拒绝不认识的字段，也可以安全忽略，但不得把未知字段误当成另一项功能。

平台功能缺失时，只关闭依赖它的操作。共享的隧道、日志、服务商设置与既有 API 必须继续工作。不得为了补齐一个平台能力而建立第二套账户、会话、审批或存储模型。

## 验证与发布门槛

测试分为四层，不能用其中一层替代另一层：

| 层级 | 目的 | 运行要求 |
| --- | --- | --- |
| 共享合同测试 | 证明各平台看到相同规则、字段和错误 | 不带平台标签，在默认目标上运行 |
| 适配器测试 | 证明宿主输入被正确转换且越界数据被拒绝 | 带对应平台标签或放在平台包，在目标系统运行 |
| 构建与静态检查 | 证明默认构建不意外包含平台依赖，专用变体可以生成 | 所有受影响配置分别构建和 `vet`/类型检查 |
| 安装与运行验证 | 证明打包、签名、启动、升级和卸载可用 | 在真实宿主或同等保真的发布前环境运行 |

最低验证矩阵如下：

- 默认 Go 测试、前端 `node --test` 与 `vet` 在 Linux、macOS、Windows 运行；默认 Web 构建在每个默认目标通过。
- 桌面应用在 macOS、Windows、Linux 分别构建；涉及系统依赖、对话框或菜单时还要运行宿主集成测试。
- `.github/scripts/check-platform-isolation.sh all` 必须证明默认依赖图不含 fnOS、macOS / Windows / Linux 各自只编译对应源文件，且前端相对路径产物可挂载到任一前缀；`Makefile` 的 `make check-isolation` 提供同一入口。
- OS 专属 `*_test.go` 在对应 OS runner 运行；仅交叉编译或在本机 `go list` 不能替代 Windows、Linux、macOS 上的真实测试。
- fnOS 使用独立的 `fnos` 构建和带标签测试，在 Linux 原生环境构建所发布的全部架构（x86_64 与 ARM64），并在真实 fnOS 设备验证安装、启动、停止、升级、卸载与统一网关访问。
- 默认 Web 与网关前缀挂载都要验证资源路径和 `ui-api` 相对路径；网关变体不得代理 `/api`、`/mcp`，不得注册遗留的桌面桥。
- Docker 验证默认产品配置、浏览器工作区、非 root 运行与只读根文件系统；它复用默认 Web 功能时不需要复制一套业务测试。
- 所有入口（`cmd/apace-desktop`、`cmd/apace-web`、`cmd/apace-fnos`）调用共享的 `internal/runuser` 守卫；新增入口必须提供同等检查，并在目标系统验证非特权运行。
- `arm64` 产物必须有架构对应的运行测试或原生 runner，不能只依赖交叉编译成功。

变更范围决定必须执行的矩阵：

| 变更内容 | 必须验证 |
| --- | --- |
| 共享业务、API、存储或权限 | 所有默认系统与所有平台变体 |
| 单一平台适配器 | 该平台的标签测试和目标环境；另选一个不包含该适配器的默认构建，证明没有被反向依赖 |
| 平台专用第三方依赖 | 依赖所在平台的全部架构，以及所有仍导入同一共享包的默认目标 |
| 只改打包或发布脚本 | 受影响产物的构建、内容校验与安装冒烟测试；无需重复不相关业务矩阵 |
| 仅改文案或视觉布局 | 对应前端检查即可，但若文案暴露平台能力，仍要验证能力不可用路径 |

平台相关 PR 必须写明：新增或改变了哪个能力、权威判断位置、受影响平台、不包含该能力的默认路径、兼容性结论和已经执行的验证。缺少真实环境验证时可以保留为未发布产物，但不得据此声称该平台已经支持。

## 决策流程

新增跨平台需求时按以下顺序判断，不要先写操作系统判断：

1. **规则是否应该共享。** 隧道、健康检查、Webhook、数据格式、备份恢复与校验始终先进入共享核心。
2. **差异是宿主能力还是交互外壳。** 进程、Socket、安装目录属于宿主适配器；通知、快捷键、布局属于前端或桌面外壳。
3. **是否需要新能力标识。** 只有在某平台确实不可用或需要前置条件时才声明能力，并把原因、失败合同和验证位置写进本文档。
4. **是否需要新平台配置。** 只有出现独立入口、独立构建标签或独立产物时才新增平台配置，同时补齐默认实现、测试、构建矩阵与产物说明。
5. **能否在共享合同内降级。** 不能为了补齐能力而复制业务实现；缺失能力时只关闭依赖它的操作，并返回可诊断结果。
6. **验证是否覆盖边界。** 至少证明默认构建未包含平台依赖、平台变体可构建、目标环境可安装运行。

## 合入检查清单

- 共享核心是否出现平台判断、`TRIM_*` 环境变量或宿主路径？
- 平台代码是否全部位于对应构建标签或按 OS 命名的文件中？
- 默认 `go build ./...`、`go test ./...` 是否仍不包含该平台包？
- 平台测试是否带有同样的构建条件？
- 新增能力是否写入能力表，并给出不可用原因与失败合同？
- 前端是否仍使用相对资源与 API 路径，没有新增平台分支？
- 数据类型、API、OpenAPI、MCP 与错误信封是否在所有平台保持一致？
- 存储迁移是否只有一条共享链，平台数据是否进入版本化迁移？
- 打包、签名、启动、升级、卸载是否在目标环境验证，或明确标注为未验证？
