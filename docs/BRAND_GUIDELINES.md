# Apace 品牌标志规范

本文是 Apace 标志、品牌色、组合方式与资产使用的正式规范。界面视觉令牌见
[DESIGN.md](../DESIGN.md)，组件与交互约束见 [UI_SYSTEM.md](UI_SYSTEM.md)。

![Apace 四路品牌总览](../brand/logo/overview.png)

以下资产路径均相对仓库根目录。

## 1. 核心概念

**四路 / Manifold**

一个圆角本地端口沿连续曲线展开为四条平行轨道，代表同一份本地配置在
Cloudflare Quick Tunnel、localtunnel、Serveo 与 localhost.run 之间并行运行。

标志只表达一个动作：**从一个本机入口，清楚地分出四条可观测的路。**

## 2. 版本与文件

| 使用场景 | 推荐文件 |
| --- | --- |
| 横向主标志 | `brand/logo/masters/apace-lockup-horizontal-color.svg` |
| 深色背景横向标志 | `brand/logo/masters/apace-lockup-horizontal-dark.svg` |
| 竖向组合 | `brand/logo/masters/apace-lockup-stacked-color.svg` |
| 透明符号 | `brand/logo/masters/apace-mark-color.svg` |
| 独立字标 | `brand/logo/masters/apace-wordmark-color.svg` |
| 桌面、浏览器与社交图标 | `brand/logo/source/apace-logo.svg` |
| 16 px 与 favicon 小尺寸 | `brand/logo/source/apace-logo@16.svg` |
| 透明方形成员 / 头像 | `brand/logo/exports/identity/apace-mark-square.svg` |
| 透明 favicon | `brand/logo/exports/identity/apace-mark-favicon.svg` |
| 自动导出的系统图标 | `brand/logo/exports/app-icons/`、`frontend/public/` |

完整颜色、黑白、单色与 PNG 版本位于 `brand/logo/exports/identity/`。主色版本名为
`*-color.svg`；深色界面使用 `*-dark.svg`；全白反白使用 `*-white.svg`；
纯黑使用 `*-black.svg`；单一品牌色使用 `*-mono-2367c9.svg`。

## 3. 构造与无缝接合

- 画布为 256 × 256；圆角源端口为 60 × 60、圆角 17，中心在 `(66, 128)`。
- 四条轨道使用 24 单位等宽，中心分别位于 `y = 44 / 100 / 156 / 212`，
  轨道间距 32，末端为圆头。
- 每条轨道从源端口内部同一中心线出发，经过相切三次曲线后进入平行段。
- 源端口与轨道必须保持**同一种颜色**。母版通过重叠与同色填充形成完整轮廓，
  使接合处没有断点、细缝或额外节点。
- 不要分别给源端口和轨道上色，不要用遮罩切出间隙，也不要把圆头改成平头。
  这些处理都会破坏连续感，并在缩放时暴露接缝。
- 字标为纯矢量几何小写 `apace`，不依赖字体文件，也不使用 `<text>`。

小尺寸母版只做一项光学调整：放大端口和轨道在圆角方砖中的占比，保持相同
几何关系和间距，让 16 px 下仍能读成四路。

## 4. 清空区与最小尺寸

定义 `u` 为轨道宽度。标志四周至少保留 **2u** 的清空区，清空区内不放置文字、
边框或其他标志。横向组合中，符号与字标之间的间距本身即按此比例建立。

| 版本 | 屏幕最小尺寸 | 印刷建议 |
| --- | ---: | ---: |
| 横向组合 | 144 px 宽 | 36 mm 宽 |
| 竖向组合 | 128 px 宽 | 32 mm 宽 |
| 独立字标 | 104 px 宽 | 28 mm 宽 |
| 主符号 | 24 px | 6 mm |
| 16 px 简化图标 | 16 px | 不用于精细印刷 |

低于主符号最小尺寸时，使用圆角方砖版本或
`brand/logo/source/apace-logo@16.svg`，不要直接缩小横向组合。

## 5. 品牌色

色值同时对齐当前 frontend-kit v2 界面。CMYK 为屏幕色换算参考，正式印刷前请
按纸张打样；Pantone 为近似匹配，需要在实体色卡上确认。

| 名称 | HEX | RGB | CMYK 参考 | Pantone 近似 | 用途 |
| --- | --- | --- | --- | --- | --- |
| Route Blue | `#2367C9` | 35 103 201 | 83 49 0 21 | 285 C | 标志主色、应用图标底、主操作 |
| Signal Teal | `#087A5B` | 8 122 91 | 93 0 25 52 | 3415 C | 在线状态、健康证据、次级强调 |
| Ink | `#17232C` | 23 35 44 | 48 20 0 83 | 433 C | 字标、标题与正文 |
| Ground | `#E9EEF1` | 233 238 241 | 3 1 0 5 | 656 C | 冷灰工作场 |
| Surface | `#FFFFFF` | 255 255 255 | 0 0 0 0 | — | 主要工作表面 |
| Dark Mark | `#6EA8FF` | 110 168 255 | 57 34 0 0 | 292 C | 深色界面中的符号 |
| Dark Ink | `#EDF3F6` | 237 243 246 | 4 1 0 4 | — | 深色界面文字 |

白色在 Route Blue 上的对比度约为 **5.45:1**。Signal Teal 保留给真实运行状态，
不要把四条轨道分别染成四种颜色，也不要用青绿表示“四个都已在线”。

### 允许的标志 / 背景组合

- 白底或 `Ground` 冷灰底：Route Blue 符号 + Ink 字标。
- Route Blue 圆角方砖：白色符号；用于应用图标、favicon 与头像。
- `#111820` 深色底：`brand/logo/masters/apace-lockup-horizontal-dark.svg`
  或 `brand/logo/masters/apace-mark-dark.svg`。
- 单色印刷或压印：全部 Ink、纯黑或全白，不拆分轨道颜色。
- 彩色照片上优先使用白色反白标志，并放在安静区域；复杂背景加实色容器。

## 6. 字体

标志字标为项目自有的几何矢量字形，不需要安装字体，也没有第三方字体授权依赖。

界面和文档沿用当前产品系统：

- 正文与标题：`-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC",
  "Microsoft YaHei", sans-serif`
- 技术值：`"SFMono-Regular", "Cascadia Code", "Liberation Mono",
  "Roboto Mono", ui-monospace, monospace`

不要用系统字体重新敲出 `apace` 来代替标志字标；需要独立字标时使用
`brand/logo/exports/identity/apace-wordmark-*.svg`。

## 7. 动效

如用于启动页或品牌短片，只使用一个动作：四条轨道从源端口依次展开，最终落在母版
位置。

- 总时长约 600 ms，四条轨道间隔 40 ms。
- 缓动使用 `cubic-bezier(0.22, 1, 0.36, 1)`。
- 不旋转、不弹跳、不改变轨道顺序，结尾必须与静态母版完全一致。
- `prefers-reduced-motion: reduce` 时直接显示静态标志。

## 8. 禁止事项

- 不拉伸、压扁、旋转或倾斜标志。
- 不改变轨道数量、间距和圆头。
- 不给源端口与轨道分色，不添加缝隙、描边、阴影、渐变或发光。
- 不从符号中单独截取一条轨道作为次级标志。
- 不重新排列横向、竖向组合中的符号与字标。
- 不在复杂照片或高对比纹理上直接叠放标志。
- 不使用低于最小尺寸的横向组合。

## 9. 重建与检查

重建几何母版、应用图标源稿、深色与颜色版本以及
`brand/logo/overview.html`：

```bash
python3 brand/logo/scripts/build_identity.py
```

重建桌面图标、系统图标、浏览器图标与 Windows 资源：

```bash
make logo
```

检查已提交的平台导出是否完整：

```bash
node brand/logo/scripts/export-logos.mjs --check
```

目录中的最终 SVG 已移除实时文字、位图、滤镜、遮罩与裁切路径。轨道使用等宽描边
是该标志有意的构造方式；源端口与轨道保持同一颜色，因此缩放和导出不会出现接缝。

## 10. 交接说明

- 商标近似检索尚未执行；公开商用前应检索目标国家或地区的商标数据库，并做反向
  图片搜索。本规范不构成法律意见。
- Pantone 与 CMYK 数值需在选定纸张和工艺后打样确认。
- 现有 5 个探索方向保存在 `brand/logo-redesign/`；C 方向已完成正式化。
