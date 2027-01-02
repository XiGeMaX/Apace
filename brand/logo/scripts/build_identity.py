#!/usr/bin/env python3
"""Build the Apace Manifold identity masters and the browser overview."""

from __future__ import annotations

import re
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "source"
MASTERS = ROOT / "masters"
EXPORTS = ROOT / "exports" / "identity"

ROUTE_BLUE = "#2367c9"
SIGNAL_TEAL = "#087a5b"
INK = "#17232c"
GROUND = "#e9eef1"
DARK_MARK = "#6ea8ff"
DARK_INK = "#edf3f6"
WHITE = "#ffffff"

LANE_Y = (44, 100, 156, 212)


def svg_document(
    *,
    view_box: str,
    title: str,
    description: str,
    body: str,
    width: int | None = None,
    height: int | None = None,
    dimensionless: bool = False,
) -> str:
    _, _, box_width, box_height = view_box.split()
    out_width = width if width is not None else box_width
    out_height = height if height is not None else box_height
    size = "" if dimensionless else f'width="{out_width}" height="{out_height}" '
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{view_box}" {size}role="img" '
        'aria-labelledby="title description">\n'
        f'  <title id="title">{title}</title>\n'
        f'  <desc id="description">{description}</desc>\n'
        f"{body}\n"
        "</svg>\n"
    )


def manifold(color: str) -> str:
    rails = "\n".join(
        f'    <path d="M68 128 C108 128 114 {y} 156 {y} H208"/>' for y in LANE_Y
    )
    return (
        f'  <g id="manifold" fill="{color}">\n'
        f'    <g fill="none" stroke="{color}" stroke-width="24" stroke-linecap="round">\n'
        f"{rails}\n"
        "    </g>\n"
        '    <rect x="36" y="98" width="60" height="60" rx="17"/>\n'
        "  </g>"
    )


def glyph_a(color: str) -> str:
    return (
        f'<path fill="{color}" fill-rule="evenodd" '
        'd="M44 84 A44 44 0 1 1 43.9 84 Z M44 102 A26 26 0 1 0 44.1 102 Z"/>'
        f'<rect x="70" y="86" width="18" height="84" fill="{color}"/>'
    )


def glyph_p(color: str) -> str:
    return (
        f'<path fill="{color}" fill-rule="evenodd" '
        'd="M44 84 A44 44 0 1 1 43.9 84 Z M44 102 A26 26 0 1 0 44.1 102 Z"/>'
        f'<rect x="0" y="86" width="18" height="128" fill="{color}"/>'
    )


def glyph_c(color: str) -> str:
    return (
        f'<path fill="{color}" fill-rule="evenodd" '
        'd="M78.67 155.09 A44 44 0 1 1 78.67 100.91 L64.49 111.99 '
        'A26 26 0 1 0 64.49 144.01 Z"/>'
    )


def glyph_e(color: str) -> str:
    return (
        f'<path fill="{color}" fill-rule="evenodd" '
        'd="M73.44 160.7 A44 44 0 1 1 88 128 L70 128 '
        'A26 26 0 1 0 61.4 147.32 Z"/>'
        f'<rect x="18" y="121" width="70" height="15" fill="{color}"/>'
    )


def wordmark(color: str, *, transform: str | None = None) -> str:
    glyphs = "\n".join(
        (
            f'    <g transform="translate({x} 0)">{glyph}</g>'
            for x, glyph in (
                (0, glyph_a(color)),
                (112, glyph_p(color)),
                (224, glyph_a(color)),
                (336, glyph_c(color)),
                (438, glyph_e(color)),
            )
        )
    )
    inner = (
        f'  <g id="wordmark" fill="{color}" aria-label="apace">\n'
        f"{glyphs}\n"
        "  </g>"
    )
    if transform:
        return f'  <g transform="{transform}">\n{inner}\n  </g>'
    return inner


def symbol_master(color: str, *, title: str, description: str, width: int | None = None) -> str:
    return svg_document(
        view_box="0 0 256 256",
        title=title,
        description=description,
        body=manifold(color),
        width=width,
        height=width,
    )


def tile_master(
    *,
    title: str,
    description: str,
    scale: float,
    radius: int,
    width: int | None = None,
    height: int | None = None,
) -> str:
    offset = 512 - 128 * scale
    radius_attr = f' rx="{radius}"' if radius else ""
    body = (
        f'  <rect width="1024" height="1024"{radius_attr} fill="{ROUTE_BLUE}"/>\n'
        f'  <g transform="translate({offset:g} {offset:g}) scale({scale:g})">\n'
        f"{manifold(WHITE)}\n"
        "  </g>"
    )
    return svg_document(
        view_box="0 0 1024 1024",
        title=title,
        description=description,
        body=body,
        width=width,
        height=height,
        dimensionless=True,
    )


def mark_master(color: str, *, dark: bool = False) -> str:
    return symbol_master(
        color,
        title="Apace 四路标志" + (" · 深色" if dark else ""),
        description="圆角本地端口经四条相切曲线展开为平行服务商轨道。",
    )


def centered_mark_master(
    color: str,
    *,
    title: str,
    description: str,
    target_height: float,
    width: int = 256,
) -> str:
    scale = target_height / 192
    offset = 128 - 128 * scale
    body = (
        f'  <g transform="translate({offset:g} {offset:g}) scale({scale:g})">\n'
        f"{manifold(color)}\n"
        "  </g>"
    )
    return svg_document(
        view_box="0 0 256 256",
        title=title,
        description=description,
        body=body,
        width=width,
        height=width,
    )


def app_icon_master() -> str:
    scale = 3.7 / 4
    offset = 128 - 128 * scale
    body = (
        f'  <rect width="256" height="256" rx="56" fill="{ROUTE_BLUE}"/>\n'
        f'  <g transform="translate({offset:g} {offset:g}) scale({scale:g})">\n'
        f"{manifold(WHITE)}\n"
        "  </g>"
    )
    return svg_document(
        view_box="0 0 256 256",
        title="Apace Manifold app icon",
        description="Route Blue 圆角方砖上的白色四路符号。",
        body=body,
        width=256,
        height=256,
    )


def wordmark_master(color: str, *, dark: bool = False) -> str:
    body = wordmark(color, transform="translate(17 -21)")
    return svg_document(
        view_box="0 0 560 256",
        title="apace 字标" + (" · 深色" if dark else ""),
        description="纯矢量几何小写 apace，字形之间无字体依赖。",
        body=body,
    )


def horizontal_master(mark_color: str, text_color: str, *, dark: bool = False) -> str:
    body = (
        '  <g id="symbol" transform="translate(28 32) scale(0.72)">\n'
        f"{manifold(mark_color)}\n"
        "  </g>\n"
        f'{wordmark(text_color, transform="translate(220 -22)")}'
    )
    return svg_document(
        view_box="0 0 800 256",
        title="Apace 横排标志" + (" · 深色" if dark else ""),
        description="四路符号与几何小写 apace 字标的横向组合。",
        body=body,
    )


def stacked_master(mark_color: str, text_color: str, *, dark: bool = False) -> str:
    body = (
        '  <g id="symbol" transform="translate(172.8 32) scale(1.15)">\n'
        f"{manifold(mark_color)}\n"
        "  </g>\n"
        f'{wordmark(text_color, transform="translate(62.2 238) scale(0.98)")}'
    )
    return svg_document(
        view_box="0 0 640 512",
        title="Apace 竖排标志" + (" · 深色" if dark else ""),
        description="四路符号居上、apace 字标居下的竖向组合。",
        body=body,
    )


def write(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")
    print("wrote", path)


def read_inline(path: Path) -> str:
    document = path.read_text(encoding="utf-8").replace(
        '<?xml version="1.0" encoding="UTF-8"?>', ""
    )
    document = re.sub(r"<title[^>]*>.*?</title>\s*", "", document, flags=re.S)
    document = re.sub(r"<desc[^>]*>.*?</desc>\s*", "", document, flags=re.S)
    document = re.sub(
        r'\srole="img"\s+aria-labelledby="[^"]+"',
        ' aria-hidden="true"',
        document,
        count=1,
    )
    return re.sub(r'\sid="[^"]+"', "", document)


def overview_html() -> str:
    horizontal = read_inline(MASTERS / "apace-lockup-horizontal-color.svg")
    horizontal_dark = read_inline(MASTERS / "apace-lockup-horizontal-dark.svg")
    mark = read_inline(MASTERS / "apace-mark-color.svg")
    mark_dark = read_inline(MASTERS / "apace-mark-dark.svg")
    wordmark = read_inline(MASTERS / "apace-wordmark-color.svg")
    app_icon = read_inline(SOURCE / "apace-logo.svg")
    app_icon_small = read_inline(SOURCE / "apace-logo@16.svg")

    swatches = (
        ("Route Blue", "行动主色 / 标志主色", ROUTE_BLUE, "#ffffff"),
        ("Signal Teal", "在线与健康状态", SIGNAL_TEAL, "#ffffff"),
        ("Ink", "字标与正文", INK, "#ffffff"),
        ("Ground", "冷灰工作场", GROUND, "#17232c"),
        ("Surface", "玻璃工作表面", WHITE, "#17232c"),
    )
    swatch_html = "\n".join(
        (
            f'<div class="swatch" style="--chip:{value};--chip-ink:{fg}">'
            f'<i></i><b>{name}</b><span>{use}</span><code>{value.upper()}</code></div>'
            for name, use, value, fg in swatches
        )
    )

    return f"""<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Apace · 四路 Manifold</title>
<style>
*{{box-sizing:border-box}}
html{{background:{GROUND};color:{INK};font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif}}
body{{margin:0;padding:56px 44px 64px;background:{GROUND}}}
.board{{width:1390px;margin:0 auto}}
header{{display:flex;align-items:flex-end;justify-content:space-between;margin:0 8px 28px}}
.eyebrow{{font-size:13px;line-height:1;letter-spacing:.15em;font-weight:700;color:{ROUTE_BLUE}}}
h1{{margin:12px 0 8px;font-size:54px;line-height:1;letter-spacing:-.04em;font-weight:760}}
.sub{{margin:0;color:#53636e;font-size:17px;line-height:1.55}}
.date{{font-size:13px;color:#6d7b84;letter-spacing:.04em}}
.card{{background:rgba(255,255,255,.92);border:1px solid rgba(255,255,255,.96);border-radius:28px;box-shadow:0 18px 48px rgba(23,35,44,.09),0 1px 2px rgba(23,35,44,.05)}}
.hero{{height:360px;display:flex;align-items:center;justify-content:center;padding:44px 76px}}
.hero svg{{width:min(880px,100%);height:auto}}
.row{{display:grid;grid-template-columns:1.25fr .75fr;gap:22px;margin-top:22px}}
.panel{{padding:28px}}
.panel h2{{font-size:14px;line-height:1.2;letter-spacing:.05em;margin:0 0 18px;color:#53636e}}
.icon-row{{display:flex;align-items:flex-end;gap:28px}}
.icon-row figure{{margin:0;text-align:center}}
.icon-row svg{{display:block;width:100%;height:100%;filter:drop-shadow(0 8px 16px rgba(35,103,201,.18))}}
.icon-row figcaption{{font-size:11px;color:#6d7b84;margin-top:8px;font-variant-numeric:tabular-nums}}
.dark{{background:#111820;border-radius:28px;padding:26px;display:flex;flex-direction:column;justify-content:space-between}}
.dark h2{{color:#b6c3cb;margin-bottom:8px}}
.dark .lock{{display:flex;align-items:center;justify-content:center;min-height:136px}}
.dark .lock svg{{width:440px;height:auto}}
.mini{{display:grid;grid-template-columns:176px 1fr;align-items:center;gap:24px;background:#f5f8f9;border-radius:20px;padding:20px}}
.mini .word svg{{width:100%;height:auto}}
.mini p{{margin:0;font-size:13px;color:#53636e;line-height:1.55}}
.palette{{display:grid;grid-template-columns:repeat(5,1fr);gap:14px;margin-top:22px}}
.swatch{{background:rgba(255,255,255,.9);border-radius:20px;padding:13px;border:1px solid rgba(255,255,255,.95)}}
.swatch i{{display:block;height:82px;border-radius:14px;background:var(--chip);box-shadow:inset 0 0 0 1px rgba(23,35,44,.08)}}
.swatch b{{display:block;font-size:15px;margin-top:13px}}
.swatch span{{display:block;font-size:11px;color:#6d7b84;margin:3px 0 7px}}
.swatch code{{font:600 11px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;color:#53636e}}
.specs{{display:grid;grid-template-columns:repeat(3,1fr);gap:18px;margin-top:22px}}
.spec{{padding:22px 24px}}
.spec small{{display:block;color:{ROUTE_BLUE};font-size:11px;font-weight:720;letter-spacing:.08em}}
.spec b{{display:block;font-size:19px;margin:8px 0 7px}}
.spec p{{margin:0;font-size:13px;color:#53636e;line-height:1.55}}
footer{{display:flex;justify-content:space-between;margin:24px 8px 0;font-size:12px;color:#6d7b84}}
</style>
</head>
<body>
<main class="board">
  <header>
    <div>
      <div class="eyebrow">APACE · 四路 / MANIFOLD</div>
      <h1>从本机出发，四条清晰的路。</h1>
      <p class="sub">圆角本地端口沿连续曲线展开为四条平行轨道，表达同一配置下并行运行的四个服务商。</p>
    </div>
    <div class="date">VISUAL IDENTITY · v1.0</div>
  </header>

  <section class="card hero" aria-label="横排主标志">{horizontal}</section>

  <section class="row">
    <div class="card panel">
      <h2>应用图标与尺寸阶梯</h2>
      <div class="icon-row">
        <figure><div style="width:156px;height:156px">{app_icon}</div><figcaption>256 / 应用图标</figcaption></figure>
        <figure><div style="width:76px;height:76px">{app_icon}</div><figcaption>96</figcaption></figure>
        <figure><div style="width:48px;height:48px">{app_icon}</div><figcaption>48</figcaption></figure>
        <figure><div style="width:32px;height:32px">{app_icon}</div><figcaption>32</figcaption></figure>
        <figure><div style="width:16px;height:16px">{app_icon_small}</div><figcaption>16 / 简化版</figcaption></figure>
      </div>
    </div>
    <div class="dark">
      <h2>深色表面</h2>
      <div class="lock">{horizontal_dark}</div>
      <div class="mini">
        <div class="word">{wordmark}</div>
        <p>字标采用纯矢量几何小写，不依赖字体文件；深色环境使用浅蓝符号和雾白文字。</p>
      </div>
    </div>
  </section>

  <section class="palette" aria-label="品牌色板">
    {swatch_html}
  </section>

  <section class="specs">
    <div class="card spec"><small>COMPOSITION</small><b>源端口 60 × 60</b><p>轨道宽 24，间距 32，四条轨道在 256 网格中光学居中。</p></div>
    <div class="card spec"><small>RESPONSE</small><b>16 px 仍读得出四路</b><p>16 px 与 favicon 使用放大版母版，保留清晰间距和圆头端点。</p></div>
    <div class="card spec"><small>COLOR</small><b>一个标志，一种主色</b><p>标志内部不靠分色制造接缝；青绿只服务在线状态与界面反馈。</p></div>
  </section>

  <footer>
    <span>Apace 快速隧道 · 本地中继台</span>
    <span>Route Blue · Signal Teal · Cool Grey Glass</span>
  </footer>
</main>
</body>
</html>
"""


def recolor_paint(document: str, color: str) -> str:
    return re.sub(r'(fill|stroke)="(?!none)[^"]+"', rf'\1="{color}"', document)


def main() -> None:
    source_logo = tile_master(
        title="Apace 四路应用标志",
        description="Route Blue 圆角方砖中的白色四路符号。",
        scale=3.7,
        radius=224,
        width=1024,
        height=1024,
    )
    source_small = tile_master(
        title="Apace 四路应用标志 · 小尺寸",
        description="为 16 px 导开放大端口和轨道的简化母版。",
        scale=4.3,
        radius=224,
        width=1024,
        height=1024,
    )
    source_bleed = tile_master(
        title="Apace 四路触控图标",
        description="无透明圆角的满幅 Route Blue 版本，供系统触控图标裁切。",
        scale=4.2,
        radius=0,
        width=1024,
        height=1024,
    )

    write(SOURCE / "apace-logo.svg", source_logo)
    write(SOURCE / "apace-logo@16.svg", source_small)
    write(SOURCE / "apace-logo@bleed.svg", source_bleed)

    master_files = {
        "apace-mark-color.svg": mark_master(ROUTE_BLUE),
        "apace-mark-dark.svg": mark_master(DARK_MARK, dark=True),
        "apace-wordmark-color.svg": wordmark_master(INK),
        "apace-wordmark-dark.svg": wordmark_master(DARK_INK, dark=True),
        "apace-lockup-horizontal-color.svg": horizontal_master(ROUTE_BLUE, INK),
        "apace-lockup-horizontal-dark.svg": horizontal_master(DARK_MARK, DARK_INK, dark=True),
        "apace-lockup-stacked-color.svg": stacked_master(ROUTE_BLUE, INK),
        "apace-lockup-stacked-dark.svg": stacked_master(DARK_MARK, DARK_INK, dark=True),
    }
    for name, content in master_files.items():
        write(MASTERS / name, content)
        write(EXPORTS / name, content)

    single_color_sets = (
        ("apace-mark", master_files["apace-mark-color.svg"], ("#000000", "#ffffff", ROUTE_BLUE, SIGNAL_TEAL)),
        ("apace-lockup-horizontal", master_files["apace-lockup-horizontal-color.svg"], ("#000000", "#ffffff", ROUTE_BLUE)),
        ("apace-lockup-stacked", master_files["apace-lockup-stacked-color.svg"], ("#000000", "#ffffff", ROUTE_BLUE)),
        ("apace-wordmark", master_files["apace-wordmark-color.svg"], ("#000000", "#ffffff", ROUTE_BLUE)),
    )
    for stem, content, colors in single_color_sets:
        for color in colors:
            suffix = "black" if color == "#000000" else "white" if color == "#ffffff" else f"mono-{color[1:].lower()}"
            write(EXPORTS / f"{stem}-{suffix}.svg", recolor_paint(content, color))

    write(
        EXPORTS / "apace-mark-square.svg",
        centered_mark_master(
            ROUTE_BLUE,
            title="Apace Manifold mark · square",
            description="四周留出 14% 安全空间的透明方形成员。",
            target_height=220.16,
        ),
    )
    write(
        EXPORTS / "apace-mark-favicon.svg",
        centered_mark_master(
            ROUTE_BLUE,
            title="Apace Manifold mark · favicon",
            description="为浏览器标签页收紧到 96% 高度且不裁切描边的符号版本。",
            target_height=245.76,
            width=64,
        ),
    )
    write(
        EXPORTS / "apace-mark-app-icon.svg",
        app_icon_master(),
    )

    write(ROOT / "overview.html", overview_html())


if __name__ == "__main__":
    main()
