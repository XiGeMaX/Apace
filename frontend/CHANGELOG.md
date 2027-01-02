# Changelog

## 0.9.12 — 2027-01-02 · 品牌、无头客户端与生命周期加固

- 启用「四路 / Manifold」品牌标志、图标与品牌规范，并更新文档截图。
- 发布独立 `apace-web` 无头客户端压缩包；Web 控制台优先绑定并拒绝本机接口占用同一端口，设置页监听地址改为就地保存模块。
- fnOS 升级与卸载改用架构生命周期二进制，临时兼容旧版 `cmd/main` 路径并保证升级期间保留数据。

## 0.9.11 — 2027-01-02 · 路由状态展示修复

- 路由故障文案仅在 `ERROR` 状态显示，历史健康错误不再误报；按服务商/隧道停用、停止中、等待启动与等待链接分别展示状态，并将历史错误放入悬浮提示。

## 0.9.10 — 2027-01-02 · fnOS Socket inode 固定

- fnOS 网关在 Linux 上通过 `O_PATH` 引用固定 Socket inode，避免旧实例退出时误删重建后的新 Socket；非 Linux 平台继续用 `os.SameFile` 判断。

## 0.9.9 — 2027-01-02 · 安全加固与核心验证

- 所有入口拒绝 root / Windows 提权令牌，统一使用 umask `077`；数据目录收紧为 `0700`，数据库与密钥文件收紧为 `0600`。
- Docker 以 `10001:10001` 非 root 构建和运行，启用只读根文件系统与 `cap_drop ALL`；fnOS 加固进程身份、升级停服与所有权修复。
- 前端轮询异步核心安装/更新/回滚结果并显示成功或失败原因；安装前执行 `cloudflared version` 验证，异常中断任务在启动时标记失败。

## 0.9.8 — 2027-01-02 · frontend-kit v2.0 重构

- 删除 Vue 3 / TypeScript / Vite / Pinia / vue-i18n / GSAP 旧前端（`src/`、`vite.config.ts`、`tsconfig.json`、依赖全部移除）。
- 换为 **frontend-kit v2.0** 单页：`kit/`（tokens / theme / motion / dots，原样引用、零改动）+ `app/`（业务层）+ 一段 `<head>` 首帧脚本（`app/boot.js`）。
- 四页：隧道 / 服务商 / 运行日志 / 设置；`APP.id='apace'`、`APP.kit='2.0.0'`、语言 `zh-CN` / `en-US`。
- 后端接口不变：Web 走 `/ui-api/rpc` + `/ui-api/events`（SSE），桌面走 Wails 桥。
- 自研 byte 模式二维码编码器（`app/qr.js`，纠错 M，版本 1–40），不引第三方库。
- 点阵舞台（`app/stage.js`，`KIT.Dots`，34000 点）与全站动效档位由 `KIT.startQ()` 分级。
- 舞台重做：背景画布改成 **10101010101** 二进制点阵（3×5 点阵字模拼的 1/0）+ 数据管道（双轨 · 管内 1/0 光脉冲 · 在线光包）；径向波 / 斜向扫描 / 「位雨」/ 指针透镜（0 翻 1）/ 点击涟漪 / 视差；修掉旧 `py.y` 导致指针透镜一直失效的 bug。
- 构建与开发改用 `node scripts/build.mjs` / `node scripts/serve.mjs`，零依赖；`node --test` 18 条规则测试。
