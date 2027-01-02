---
name: Apace 本地中继台
description: A calm, material-aware local relay desk for temporary public links.
colors:
  ground: "#e9eef1"
  ground-deep: "#dce4e8"
  surface: "#ffffff"
  surface-muted: "#f5f8f9"
  ink: "#17232c"
  ink-soft: "#53636e"
  ink-faint: "#6d7b84"
  line: "#d9e1e5"
  line-strong: "#b7c4cb"
  accent: "#2367c9"
  accent-dark: "#184f9d"
  accent-soft: "#e8f0fc"
  live: "#087a5b"
  live-soft: "#ddf3e9"
  warn: "#965506"
  warn-soft: "#fbedd7"
  danger: "#b33b35"
  danger-soft: "#fae5e2"
  focus: "#2367c9"
  on-accent: "#ffffff"
  on-danger: "#ffffff"
darkColors:
  ground: "#111820"
  ground-deep: "#0b1117"
  surface: "#18222a"
  surface-muted: "#1c2831"
  ink: "#edf3f6"
  ink-soft: "#b6c3cb"
  ink-faint: "#91a1aa"
  line: "#2b3943"
  line-strong: "#465861"
  accent: "#6ea8ff"
  accent-dark: "#9ac5ff"
  accent-soft: "#192b40"
  live: "#58d6ad"
  live-soft: "#12332b"
  warn: "#f1bb69"
  warn-soft: "#362815"
  danger: "#ff928a"
  danger-soft: "#3b1e1f"
  focus: "#8ab8ff"
  on-accent: "#07111a"
  on-danger: "#180807"
materials:
  light:
    header: "rgba(248, 250, 251, 0.84)"
    surface: "rgba(252, 253, 254, 0.74)"
    surfaceMuted: "rgba(243, 247, 249, 0.72)"
    raised: "rgba(255, 255, 255, 0.86)"
    control: "rgba(255, 255, 255, 0.68)"
    floating: "rgba(255, 255, 255, 0.96)"
    scrim: "rgba(18, 28, 35, 0.32)"
    edge: "rgba(255, 255, 255, 0.92)"
    hairline: "rgba(118, 139, 150, 0.22)"
  dark:
    header: "rgba(15, 22, 28, 0.86)"
    surface: "rgba(23, 32, 39, 0.8)"
    surfaceMuted: "rgba(28, 39, 47, 0.78)"
    raised: "rgba(39, 52, 61, 0.92)"
    control: "rgba(21, 30, 37, 0.84)"
    floating: "rgba(19, 28, 35, 0.97)"
    scrim: "rgba(2, 7, 10, 0.62)"
    edge: "rgba(255, 255, 255, 0.13)"
    hairline: "rgba(165, 190, 204, 0.17)"
typography:
  family: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
  machine: '"SFMono-Regular", "Cascadia Code", "Liberation Mono", "Roboto Mono", monospace'
  headline:
    size: "26.4–32px"
    weight: 720
    lineHeight: 1.12
    letterSpacing: 0
  title:
    size: "16.8px"
    weight: 690
    lineHeight: 1.3
    letterSpacing: 0
  body:
    size: "14px"
    weight: 400
    lineHeight: 1.5
    letterSpacing: 0
  label:
    size: "11.5px"
    weight: 620
    lineHeight: 1.4
    letterSpacing: 0
rounded:
  xs: "5px"
  control: "8px"
  surface: "8px"
  panel: "14px"
  pill: "999px"
spacing:
  micro: "4px"
  compact: "8px"
  group: "12px"
  block: "16px"
  section: "24px"
  view: "32px"
motion:
  fast: "100ms"
  standard: "170ms"
  navigation: "240ms"
  view: "240ms"
  easeOut: "cubic-bezier(0.22, 1, 0.36, 1)"
components:
  button-primary:
    background: "{colors.accent}"
    foreground: "{colors.on-accent}"
    radius: "{rounded.control}"
    height: "38px"
  button-secondary:
    background: "{materials.light.control}"
    foreground: "{colors.ink}"
    radius: "{rounded.control}"
    height: "38px"
  input:
    background: "{materials.light.control}"
    foreground: "{colors.ink}"
    radius: "{rounded.control}"
    height: "40px"
  toast:
    background: "{materials.light.floating}"
    radius: "{rounded.control}"
    blur: "34px"
  settings-section:
    background: "{materials.light.surface}"
    radius: "{rounded.surface}"
    minHeight: "76px"
---

# Apace 视觉系统

## 1. 核心方向

**Creative North Star: Local Relay Desk / 本地中继台**

Apace 是一张持续工作的本地中继台。用户从本机地址出发，选择服务商，得到临时公网
入口。界面不把这件事切成一堆互不相干的仪表盘卡片，而是持续回答三个问题：

1. 哪些本地地址正在中继？
2. 每条线路经过哪个服务商，当前是否可用？
3. 下一步应该复制、打开、检查、配置，还是处理异常？

设计目标是安静、精确、可扫描、适合长期重复使用。信息可以密集，但层级、方向、状态
和操作必须始终清楚。

## 2. 设计原则

1. **路线优先。** 隧道沿“本地起点 -> 服务商 -> 公网终点 -> 健康证据”阅读。
2. **就地操作。** 动作靠近它影响的隧道、服务商、日志或设置，不把用户推离上下文。
3. **渐进呈现。** 常用内容直接显示，复杂设置和配置按需展开。
4. **状态有冗余。** 颜色只辅助表达，状态同时使用文字、图标、位置或控件形态。
5. **材质表达层级。** 材质用于区分工作场、工作表面、控件和浮动层，不用于装饰。
6. **可逆优先。** 普通状态变化立即反馈；只有不可逆或高风险操作才使用确认。
7. **保持空间记忆。** 页面切换保留滚动位置，浮层从触发源出现并按同一路径退出。
8. **性能属于视觉质量。** 大面积表面不使用实时模糊，动效只改变合成友好属性。

## 3. 应用结构

### 顶部工具带

顶部工具带是固定扫描层，包含品牌、四个主视图和固定主题切换。主视图顺序固定为
隧道、服务商、运行日志、设置。当前视图使用单层滑动材质、文字颜色和
`aria-current="page"` 共同标识，导航项本身不再各自叠加剧部选中背景。

主题切换固定在视口右上角，始终使用同一材质、尺寸和触达位置。跟随系统、固定浅色和
固定深色分别使用系统主题、太阳和月亮图标，可访问名称同时说明当前模式和下一步动作。
工具带不显示版本号、运行来源文字或状态圆点，避免把次要信息当作持续占用注意力的导航
信息。应用版本只在设置页展示。

### 工作台

工作台是唯一主滚动平面，最大内容宽度 1320px。所有主视图共享相同外边距、标题节奏、
控件高度和表面边界。页面直接进入工作内容，不使用营销式首屏、装饰插画或占位统计。

### 工作单元

隧道、服务商、日志和设置以连续区域组织，而不是同质卡片网格：

- 隧道是独立工作单元，内部端口和服务商线路共用一块连续表面。
- 服务商是一个五行连续账本，配置在当前行内展开。
- 日志是固定列的连续事件表。
- 设置是一个全宽手风琴账本，每个分区是原生 `<details>`。

父表面负责圆角、边界和阴影。内部行只使用分隔线、状态底色和局部留白，不重复抬升。

## 4. 主题系统

### 亮色与深色

亮色和深色不是简单反相，而是两套分别校准的语义令牌。两套主题共享同一组件几何、
排版、状态逻辑和交互反馈，只替换颜色、材质、阴影和可读性辅助值。

| 语义 | 亮色 | 深色 | 用途 |
| --- | --- | --- | --- |
| 工作场 | `#e9eef1` | `#111820` | 应用背景 |
| 工作表面 | `#ffffff` | `#18222a` | 隧道、服务商、日志、设置 |
| 次级表面 | `#f5f8f9` | `#1c2831` | 分组、上传、空状态 |
| 主文本 | `#17232c` | `#edf3f6` | 标题和结构 |
| 次文本 | `#53636e` | `#b6c3cb` | 说明和元数据 |
| 动作蓝 | `#2367c9` | `#6ea8ff` | 主操作和焦点 |
| 在线青绿 | `#087a5b` | `#58d6ad` | 健康与成功 |
| 注意琥珀 | `#965506` | `#f1bb69` | 降级与待检查 |
| 故障红 | `#b33b35` | `#ff928a` | 失败与不可逆风险 |

深色模式的面板亮度差更小，因此依靠边缘、局部状态底色和文字层级维持结构。深色下的
主按钮文字使用 `--on-accent`，不直接复用白色；危险按钮同理使用 `--on-danger`。

### 跟随系统与手动覆盖

主题状态集中在 `frontend/src/lib/theme.ts`：

1. `localStorage["apace.theme"]` 保存 `system`、`light` 或 `dark` 三态偏好。
2. 没有存储值或偏好为 `system` 时，使用 `prefers-color-scheme` 并监听系统变化。
3. 点击固定主题按钮后，按“跟随系统 -> 与系统相反的固定主题 -> 与系统一致的固定
   主题 -> 跟随系统”循环，保证用户可到达三种状态。
4. 固定主题优先于后续系统变化；切回 `system` 后立即恢复跟随。
5. 存储值无效时视为 `system`，继续跟随系统。
6. 其他窗口修改同一存储键时，通过 `storage` 事件同步。
7. 存储不可访问时仍允许当前会话切换，不阻塞应用。
8. 主题在 Vue 挂载前初始化，避免首帧闪烁。

运行时在 `<html>` 写入 `data-theme="light|dark"` 和 `color-scheme`，并同步
`meta[name="theme-color"]`。亮色主题色为 `#e9eef1`，深色主题色为 `#111820`。

## 5. 全局高级材质

高级材质是全局组件语言。所有表面、控件、状态和浮层必须组合
`frontend/src/styles.css` 中的现有令牌，不能另建局部玻璃样式。

### 层级

| 层级 | Token | 表现 | 使用位置 |
| --- | --- | --- | --- |
| 场 | `--ground` / `--ground-deep` | 矿物色工作台与细点阵 | 应用背景 |
| 工作表面 | `--material-surface` | 半透明表面、薄光、内嵌边缘 | 隧道、账本、日志、设置 |
| 次级表面 | `--material-surface-muted` | 低对比分组表面 | 端口、上传、配置区 |
| 抬升表面 | `--material-raised` | 更高不透明度与边缘高光 | 激活导航、选中项 |
| 控件表面 | `--material-control` | 内嵌边缘与轻阴影 | 按钮、字段、开关 |
| 浮动表面 | `--material-floating` | 高不透明度、强扩散阴影 | 抽屉、弹窗、选择器、Toast |
| 工具带 | `--material-header` | 薄玻璃与实时模糊 | 顶部工具带、抽屉头尾 |
| 遮罩 | `--material-scrim` | 深色分离层 | 模态与抽屉背景 |

### 统一细节

- `--material-sheen` 是顶部短光，不形成大面积装饰渐变。
- `--material-inset` 用内侧顶光、内轮廓和底边暗线塑造薄而硬的材质。
- `--material-edge` 是高光边缘，`--material-hairline` 是结构分界。
- 一个区域只有一层外部阴影。父表面负责抬升，内部行不再变成浮动卡片。
- 浅色材质不叠浅色材质。浮层内字段使用更高不透明白底，避免透光叠加。
- 所有按钮、输入框、选择器、开关、状态、Toast、弹窗和抽屉共享同一圆角、焦点、
  按压和禁用规则。

### 模糊边界

实时模糊只用于真正覆盖内容并承担层级的表面：

- `--blur-chrome: 24px`：顶部工具带、抽屉头尾。
- `--blur-float: 34px`：抽屉、弹窗、选择面板、Toast。
- `--blur-thin: 12px`：少数需要局部分离的次级浮层。

工作表面不使用 `backdrop-filter`。大面积模糊会增加合成成本，也会降低文字对比。
必须同时声明 `-webkit-backdrop-filter`。

### 降级

- 浏览器不支持背景模糊时，材质 token 自动切换为实色近白或深灰表面。
- `prefers-reduced-transparency: reduce` 移除模糊和薄光，保留实色表面及边界。
- `prefers-contrast: more` 加强文字、边框和表面不透明度。
- `forced-colors: active` 移除装饰阴影，使用 `CanvasText` 表达结构。

## 6. 排版与间距

系统字体承担中文和跨平台界面，保持熟悉字形、光学尺寸和清晰行高。等宽字体只用于
URL、端口、版本、时间、延迟和代码值。

- 页面标题：约 26.4 至 32px，字重 720，行高 1.12。
- 区段标题：约 16.8px，字重 690，行高 1.3。
- 正文：14px，常规字重，行高 1.5。
- 控件标签：11.5px，字重约 620。
- 所有文字 `letter-spacing: 0`。

间距使用 4、8、12、16、20、24、32、40、48px 的固定节奏。紧凑不等于拥挤，动作、
状态和其影响对象之间必须保留可预测距离。

## 7. 控件系统

### 按钮

- 主按钮只用于当前区域最明确的提交动作。
- 次按钮用于并行动作，文字按钮用于低优先级行内动作。
- 默认高度 38px，紧凑高度 32px。
- 按下立即缩放至约 `0.98`，悬停不改变布局尺寸。
- 图标来自 Lucide；只有图标的按钮必须有可访问名称和 `title`。

### 字段

输入框高度 40px，使用控件材质、内嵌边缘和清晰边界。聚焦时使用动作蓝边界与低透明
焦点环。错误说明靠近字段，并以文字而非仅边框颜色表达。

### 选择器、开关与分段控件

- 选择器使用组合框语义和 Teleport 浮层，支持键盘导航。
- 开关使用 `role="switch"`，标签描述结果，例如“启用 Cloudflare”。
- 分段控件只用于少量互斥模式，选中状态同时使用底色与可访问状态。

## 8. 页面与关键流程

### 隧道

隧道折叠态显示名称、协议、本地地址、端口数、在线数和服务商标记。展开后按路线顺序
展示本地起点、服务商和公网终点。复制、打开、二维码、健康检查和服务商移除动作靠近
对应证据。整条隧道的编辑、刷新、删除、开关和折叠集中在摘要行右侧；删除与开关之间有
细分隔，开关紧邻折叠按钮，折叠后仍可直接管理整条隧道。停用线路降低强调并隐藏整条
链接刷新动作，但不删除信息和配置入口。

隧道启动、整条刷新或单服务商链接刷新后，评分先进入“正在检测”等待态，不立即复用旧
分数。后台等待 3 秒再开始首次健康检查；新检查结果写入快照后，对应线路才恢复评分与
时间。不同服务商使用独立等待状态，单条线路刷新不会遮住其他线路的已有证据。隧道开关
和链接刷新使用独立忙碌状态；切换隧道时只有开关进入加载态，刷新图标保持静止。

### 服务商

五个服务商固定顺序排在连续账本中。启用和停用只通过开关表达，不再显示“已启用”或
“已停用”文字。启用时保留健康状态标记；停用时降低整行强调，检查与核心更新等依赖
运行的动作不可用，配置仍可进入。

### 日志

日志先显示隧道上下文，再提供搜索、级别筛选和事件表。时间、级别、服务商和消息保持
稳定列；窄屏按语义换行。日志区域使用 `role="log"` 和 `aria-live="polite"`。

### 设置

设置页面没有左侧导航、横向标签或滚动高亮索引。五个分区在同一全宽账本中平铺：

1. 本机接口
2. Webhook
3. 本地数据
4. 显示设置
5. 应用

每个分区使用原生 `<details>` 折叠，默认全部关闭。摘要行始终显示分区图标、标题、
一句说明和必要状态或标签。交互控件只出现在展开区域，摘要行保持为稳定的扫描入口。
这减少初始视觉负担，避免设置页出现两套导航，也让移动端无需横向滚动。

Webhook 分区使用与接口、存储、显示和应用分区相同的动作蓝图标底色，不再用警告琥珀
色暗示整个分区处于异常状态。警告色只留给实际失败和降级证据。

显示设置分区包含主题与界面语言两行：主题为“浅色 / 跟随系统 / 深色”，语言为
“简体中文 / English”。两行共用同一种 `.sg` 分段控件与滑块动效；每行左侧显示名称
与一句说明，窄屏下控件换到说明下方。

同一分区还提供八种来自 OpenMailX 的动态 ASCII 背景演示。卡片内的画布实时播放对应
预设，点击后应用到整个工作区并保存在当前设备；减少动态效果时显示静止帧。

新安装默认不设置监听地址，不占用本地 TCP 端口。监听地址拆分为“主机地址”和“端口”两个字段。两者必须同时填写，或同时留空以停止
监听；IPv6 主机会在提交时自动写成 `[::1]:17890`。监听地址作为独立模块，主机、端口
与“复原 / 重置 / 保存”按钮同行排列，不再使用底部悬浮保存条；复原按钮把字段恢复为
默认 `127.0.0.1:17890`，保存按钮随未保存改动启用，校验错误与保存后预览就地显示在
字段下方。Web 控制台先于本机接口启动，并拒绝把监听地址设成 Web 控制台占用的端口，
保证改坏监听地址后仍能通过 Web 进入设置修复。Docker 部署提示明确说明 Web 端口
映射，例如 `8080:8080`，并说明 REST 与 MCP 通过该入口代理访问，不需要额外发布内部
监听端口。

### 静态 HTML

静态站点选择流程以“选择后立即上传”为默认行为：

1. 选择文件、选择文件夹或拖入文件后自动校验 HTML 入口并上传。
2. 上传中显示统一进度条，所有会改变当前上传的操作暂时禁用。
3. 上传成功后清空待上传列表，显示“文件已上传。继续添加服务商，然后保存隧道。”
4. 页面平滑滚动到服务商路由，并把焦点移到服务商选择器。
5. 上传失败时保留暂存文件，在文件列表上方显示错误和重试入口。
6. 文件和文件夹列表最高 152px，避免长站点把服务商和保存动作推到难以到达的位置。

## 9. Toast

所有 Toast 使用统一的紧凑浮动材质、顶部薄光、内嵌边缘、语义色轻染和扩散阴影。
桌面宽度限制为 300px，最小高度约 52px；标题和详情整体居中。成功、错误和信息共享
同一结构，只改变：

- 左侧 2px 强调线。
- 图标底色和图标颜色。
- 语义状态角色。

亮色使用近白浮动材质，深色使用近黑浮动材质。语义柔和色只作为低透明材质层，不覆盖
可读文字。Toast 不再维护独立暗色主题，也不再只在深色时使用另一套玻璃效果。错误使用
`role="alert"`，其余使用 `role="status"`。关闭按钮位于右上角，内容始终围绕可用宽度
居中。移动端铺满左右安全边距。

## 10. 动效

- 按压反馈在指针按下时立即开始，约 80 至 100ms。
- 导航滑动材质和页面内容切换共享 240ms 时长与同一条指数缓出曲线；进入和退出方向
  随主视图顺序改变，当前标签与内容在同一帧开始状态变化。
- 页面切换使用交叠透明度与 8px 级水平位移。离场页绝对定位在内容框内，不改变滚动
  高度；主滚动容器和滚动位置保持连续。
- 选择浮层从触发器方向展开，并让透明度、缩放和材质一起出现。
- 抽屉和对话框使用临界阻尼弹簧，不锁死用户输入。
- Toast 从右下进入，使用短距离位移和透明度变化。
- 减少动态模式移除位移、缩放和循环动画，只保留帮助理解状态的短变化。

动画只改变 `transform`、`opacity` 和必要的 `filter`。不使用全屏移动背景或长时间循环
运动。浮层退出路径与进入路径一致。

## 11. 响应式

- `1100px`：收窄工具带与页面边距，服务商动作换行。
- `900px`：调整路线列宽与 Webhook 字段网格。
- `720px`：工具带分为品牌与导航两行，抽屉全宽，路线上下堆叠，Toast 贴边。
- `480px`：导航保留文字并隐藏部分图标，危险和主要抽屉动作全宽。

所有断点必须保持：无页面级横向滚动，文字不覆盖动作，长 URL 可省略但可复制，关键
主操作仍在首屏或一次明确滚动内可达。

## 12. 性能与可访问性

- 非首屏主视图和浮层使用异步加载。
- 工作表面不使用背景模糊。
- 监听器只在组件需要时注册，并在关闭或卸载时移除。
- 页面切换缓存滚动位置，避免重复布局和跳动。
- 焦点环始终可见，图标动作始终有名称，隐藏内容从辅助技术树和 Tab 顺序中移除。
- 对话框锁定背景焦点，关闭后恢复来源焦点。
- `prefers-reduced-motion`、`prefers-reduced-transparency`、`prefers-contrast` 和
  `forced-colors` 都有明确降级。

## 13. 实现索引

现行前端是 frontend-kit v2.0.0 单页（无框架、无打包器）。本文件的调色板在
`frontend/app/tokens-apace.css` 里按套件令牌名落地。

- 套件 L1–L5（令牌 / 主题 / 外壳 / 控件 / 动效引擎）：`frontend/kit/`（原样未改）
- 令牌取值（本文件调色板 → 套件变量）：`frontend/app/tokens-apace.css`
- 业务样式（卡片、列表、舞台、弹层内容）：`frontend/app/app.css`
- 外壳控件实现（rail 液态高亮、Seg 分段控件（含主题与语言）、开关、sheet、confirm、toast）：`frontend/app/ui.js`
- 页面与状态、RPC、轮询、i18n：`frontend/app/app.js`、`frontend/app/i18n.js`
- 画布舞台（背景 = 10101010101 二进制点阵，中间 = 本机 → 公网 数据管道）：`frontend/app/stage.js`
- 本地二维码：`frontend/app/qr.js`（1080×1350 品牌成品图：中心项目标志、横排字标、
  `XiGeMaX/Apace` 署名与对应服务商 logo；矩阵仍由本地 byte 模式编码器生成）
- 动态 ASCII 背景：`frontend/app/ascii.js`（八种预设改编自 XiGeMaX/OpenMailX，
  Apache-2.0；同一 `KIT.scene` 帧循环）
- 首帧防闪与启动：`frontend/app/boot.js`、`frontend/app/start.js`

> 本文其余章节里出现的 `frontend/src/...` 路径是 2026-12 重构前的 Vue 实现索引，
> 对应能力现在都在上表列出的 `frontend/app/*` 文件里。

更细的组件约束与验收项见 [docs/UI_SYSTEM.md](docs/UI_SYSTEM.md)，品牌标志与资产
使用规范见 [docs/BRAND_GUIDELINES.md](docs/BRAND_GUIDELINES.md)，设计叙事见
[docs/design/LOCAL_RELAY_DESK.md](docs/design/LOCAL_RELAY_DESK.md)。
