# Apace logo

正式品牌标志为 **四路 / Manifold**：一个圆角本地端口沿相切曲线展开为四条
平行轨道，对应同一配置下并行运行的四个隧道服务商。

它取代旧的 Relay Mark。图形与字标全部由路径和基础几何构成，无 `<text>`、
位图、滤镜或字体授权依赖。

## 主要文件

- [`docs/BRAND_GUIDELINES.md`](../../docs/BRAND_GUIDELINES.md)：完整使用规范、
  清空区、最小尺寸、颜色与禁止事项。
- `overview.png` / `overview.html`：品牌总览图。
- `presentation.html` 与 `presentation-slides/`：最终展示板与应用场景。
- `source/apace-logo.svg`：1024 单位应用图标母版。
- `source/apace-logo@16.svg`：16 px 与 favicon 使用的放大版母版。
- `source/apace-logo@bleed.svg`：无透明圆角的触控图标满幅母版。
- `masters/`：透明符号、字标、横排、竖排与深色源文件。
- `exports/identity/`：颜色、黑色、白色、单色、透明方形、favicon、应用图标
  及对应 PNG。
- `exports/apace-logo/`：16–1024 px SVG 尺寸阶梯。
- `exports/app-icons/`：PNG、Windows ICO 与 macOS ICNS。
- `scripts/build_identity.py`：重建品牌母版与 overview。
- `scripts/export-logos.mjs`：重建平台与浏览器图标并校验导出。
- `scripts/generate-windows-resources.sh`：把 ICO 写入 Windows 可执行资源。

平台导出同时写入：

- `frontend/public/apace-logo.svg`
- `frontend/public/favicon.svg`
- `frontend/public/favicon.ico`
- `frontend/public/favicon-16.png`
- `frontend/public/favicon-32.png`
- `frontend/public/apple-touch-icon.png`

## 配色

| Token | Value |
| --- | --- |
| Route Blue | `#2367c9` |
| Signal Teal | `#087a5b` |
| Ink | `#17232c` |
| Ground | `#e9eef1` |
| Dark Mark | `#6ea8ff` |

标志内部只使用一种颜色；Signal Teal 用于当前产品的在线状态，不用于给四条轨道
分别着色。

## 重建

重建品牌几何母版：

```bash
python3 brand/logo/scripts/build_identity.py
```

重建应用图标、浏览器图标与 Windows 资源：

```bash
make logo
```

只校验已提交的平台导出：

```bash
node brand/logo/scripts/export-logos.mjs --check
```

图片栅格化需要 `sips`、Chrome/Chromium、ImageMagick 或兼容的 SVG 渲染器。
