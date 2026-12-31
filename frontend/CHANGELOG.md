# Changelog

## 0.8.92 — 2026-12-31 · frontend-kit v2.0 重构

- 删除 Vue 3 / TypeScript / Vite / Pinia / vue-i18n / GSAP 旧前端（`src/`、`vite.config.ts`、`tsconfig.json`、依赖全部移除）。
- 换为 **frontend-kit v2.0** 单页：`kit/`（tokens / theme / motion / dots，原样引用、零改动）+ `app/`（业务层）+ 一段 `<head>` 首帧脚本（`app/boot.js`）。
- 四页：隧道 / 服务商 / 运行日志 / 设置；`APP.id='apace'`、`APP.kit='2.0.0'`、语言 `zh-CN` / `en-US`。
- 后端接口不变：Web 走 `/ui-api/rpc` + `/ui-api/events`（SSE），桌面走 Wails 桥。
- 自研 byte 模式二维码编码器（`app/qr.js`，纠错 M，版本 1–40），不引第三方库。
- 点阵舞台（`app/stage.js`，`KIT.Dots`，34000 点）与全站动效档位由 `KIT.startQ()` 分级。
- 舞台重做：背景画布改成 **10101010101** 二进制点阵（3×5 点阵字模拼的 1/0）+ 数据管道（双轨 · 管内 1/0 光脉冲 · 在线光包）；径向波 / 斜向扫描 / 「位雨」/ 指针透镜（0 翻 1）/ 点击涟漪 / 视差；修掉旧 `py.y` 导致指针透镜一直失效的 bug。
- 构建与开发改用 `node scripts/build.mjs` / `node scripts/serve.mjs`，零依赖；`node --test` 18 条规则测试。
