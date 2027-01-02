#!/usr/bin/env python3
"""Build the refined Apace logo concepts (black-first, no live text)."""

from __future__ import annotations

import math
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "concepts"
INK = "#111111"


def point(cx: float, cy: float, radius: float, degrees: float) -> tuple[float, float]:
    radians = math.radians(degrees)
    return cx + radius * math.cos(radians), cy + radius * math.sin(radians)


def n(value: float) -> str:
    text = f"{value:.2f}".rstrip("0").rstrip(".")
    return "0" if text == "-0" else text


def sector(cx: float, cy: float, outer: float, inner: float, start: float, end: float) -> str:
    span = end - start
    large = 1 if span > 180 else 0
    ox1, oy1 = point(cx, cy, outer, start)
    ox2, oy2 = point(cx, cy, outer, end)
    ix1, iy1 = point(cx, cy, inner, start)
    ix2, iy2 = point(cx, cy, inner, end)
    return (
        f"M{n(ox1)} {n(oy1)} A{n(outer)} {n(outer)} 0 {large} 1 {n(ox2)} {n(oy2)} "
        f"L{n(ix2)} {n(iy2)} A{n(inner)} {n(inner)} 0 {large} 0 {n(ix1)} {n(iy1)} Z"
    )


def bulb_neck(x0: float, cy: float, half: float, cx: float, r: float, fillet: float) -> str:
    """Horizontal bar starting at x0 and swelling into a round node via tangent fillets."""
    top = cy - half
    bottom = cy + half
    dy = half + fillet
    reach = r + fillet
    dx = math.sqrt(max(0.0, reach * reach - dy * dy))
    fx = cx - dx
    tx = cx - dx * r / reach
    ty_top = cy - dy * r / reach
    ty_bottom = cy + dy * r / reach
    return (
        f"M{n(x0)} {n(top)} H{n(fx)} A{n(fillet)} {n(fillet)} 0 0 0 {n(tx)} {n(ty_top)} "
        f"A{n(r)} {n(r)} 0 1 1 {n(tx)} {n(ty_bottom)} "
        f"A{n(fillet)} {n(fillet)} 0 0 0 {n(fx)} {n(bottom)} H{n(x0)} Z"
    )


def top_bulb_neck(xc: float, y_base: float, half: float, cy: float, r: float, fillet: float) -> str:
    """Vertical bar rising into a round node above it, with tangent fillets on both sides."""
    reach = r + fillet
    dx = half + fillet
    dy = math.sqrt(max(0.0, reach * reach - dx * dx))
    fy = cy + dy
    tx = xc - dx * r / reach
    ty = cy + dy * r / reach
    return (
        f"M{n(xc - half)} {n(y_base)} V{n(fy)} "
        f"A{n(fillet)} {n(fillet)} 0 0 0 {n(tx)} {n(ty)} "
        f"A{n(r)} {n(r)} 0 1 1 {n(2 * xc - tx)} {n(ty)} "
        f"A{n(fillet)} {n(fillet)} 0 0 0 {n(xc + half)} {n(fy)} "
        f"V{n(y_base)} Z"
    )


def svg(title: str, desc: str, body: str, view_box: str = "0 0 256 256") -> str:
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{view_box}" width="{view_box.split()[2]}" '
        f'height="{view_box.split()[3]}" role="img" aria-labelledby="title description">\n'
        f'  <title id="title">{title}</title>\n'
        f'  <desc id="description">{desc}</desc>\n'
        f"{body}\n"
        "</svg>\n"
    )


def symbol_a() -> str:
    body = (
        f'  <path d="M34 208 L92 48 L150 208" fill="none" stroke="{INK}" stroke-width="28" '
        'stroke-linecap="round" stroke-linejoin="round"/>\n'
        f'  <path d="{bulb_neck(58, 156, 14, 214, 22, 8)}" fill="{INK}"/>'
    )
    return svg(
        "Apace concept A — Exit A",
        "A geometric capital A whose crossbar flows into a fused round node.",
        body,
    )


def symbol_b() -> str:
    body = (
        f'  <path d="M128 50 H86 A40 40 0 0 0 46 90 V166 A40 40 0 0 0 86 206 H162 '
        'A40 40 0 0 0 202 166 V112" fill="none" '
        f'stroke="{INK}" stroke-width="28" stroke-linecap="round" stroke-linejoin="round"/>\n'
        f'  <path d="{top_bulb_neck(202, 114, 14, 86, 23, 7)}" fill="{INK}"/>'
    )
    return svg(
        "Apace concept B — Open Frame",
        "A rounded square frame opens at the upper right and its side rail flows into a fused knob.",
        body,
    )


def symbol_c() -> str:
    rails = []
    for y in (56, 104, 152, 200):
        rails.append(f'    <path d="M68 128 C108 128 114 {y} 156 {y} H208"/>')
    body = (
        f'  <g fill="none" stroke="{INK}" stroke-width="24" stroke-linecap="round">\n'
        + "\n".join(rails)
        + "\n  </g>\n"
        f'  <rect x="36" y="98" width="60" height="60" rx="17" fill="{INK}"/>'
    )
    return svg(
        "Apace concept C — Fanout",
        "A rounded-square source fans out through tangent curves into four parallel provider rails.",
        body,
    )


def symbol_d() -> str:
    path = (
        "M66 124 H76.89 "
        "A22 22 0 0 1 92.44 130.44 "
        "L109.03 147.03 "
        "A24 24 0 0 0 142.97 147.03 "
        "L174.97 115.03 "
        "A24 24 0 0 1 191.94 108 "
        "H203.03"
    )
    body = (
        f'  <rect x="16" y="92" width="56" height="64" rx="16" fill="{INK}"/>\n'
        f'  <path d="{path}" fill="none" stroke="{INK}" stroke-width="28" stroke-linecap="butt" '
        'stroke-linejoin="round"/>\n'
        f'  <path d="{bulb_neck(203.03, 108, 14, 220, 20, 7)}" fill="{INK}"/>'
    )
    return svg(
        "Apace concept D — Verified Route",
        "A continuous route leaves a local square, rounds through a check, and swells into a public node.",
        body,
    )


def glyph_a(notch: bool = False) -> str:
    if notch:
        bowl = sector(44, 128, 44, 26, 72, 360)
    else:
        bowl = "M44 84 A44 44 0 1 1 43.9 84 Z M44 102 A26 26 0 1 0 44.1 102 Z"
    return (
        f'<path fill="{INK}" fill-rule="evenodd" d="{bowl}"/>'
        f'<rect x="70" y="86" width="18" height="84" fill="{INK}"/>'
    )


def glyph_p() -> str:
    ring = "M44 84 A44 44 0 1 1 43.9 84 Z M44 102 A26 26 0 1 0 44.1 102 Z"
    return (
        f'<path fill="{INK}" fill-rule="evenodd" d="{ring}"/>'
        f'<rect x="0" y="86" width="18" height="128" fill="{INK}"/>'
    )


def glyph_c() -> str:
    return f'<path fill="{INK}" fill-rule="evenodd" d="{sector(44, 128, 44, 26, 38, 322)}"/>'


def glyph_e() -> str:
    bowl = sector(44, 128, 44, 26, 48, 360)
    return (
        f'<path fill="{INK}" fill-rule="evenodd" d="{bowl}"/>'
        f'<rect x="18" y="121" width="70" height="15" fill="{INK}"/>'
    )


def wordmark(notch: bool = False) -> str:
    parts = [
        f'<g id="wordmark" transform="translate(249 0)">',
        f'  <g transform="translate(0 0)">{glyph_a(notch)}</g>',
        f'  <g transform="translate(112 0)">{glyph_p()}</g>',
        f'  <g transform="translate(224 0)">{glyph_a(notch)}</g>',
        f'  <g transform="translate(336 0)">{glyph_c()}</g>',
        f'  <g transform="translate(438 0)">{glyph_e()}</g>',
        "</g>",
    ]
    return "\n".join(parts)


def lockup(symbol_body: str, notch: bool = False, transform: str = "translate(30 42) scale(0.70)") -> str:
    body = (
        f'  <g id="symbol" transform="{transform}">\n'
        f"{symbol_body}\n"
        "  </g>\n"
        f"{wordmark(notch)}"
    )
    return svg(
        "Apace logo lockup",
        "Apace symbol with the custom geometric lowercase apace wordmark.",
        body,
        "0 0 800 256",
    )


def symbol_e() -> str:
    # Geometric lowercase a: tangent bowl-to-stem join, open lower-right aperture.
    bowl = sector(128, 128, 84, 56, 72, 360)
    body = (
        f'  <g fill="{INK}">\n'
        f'    <path fill-rule="evenodd" d="{bowl}"/>\n'
        '    <rect x="184" y="48" width="28" height="160"/>\n'
        "  </g>"
    )
    return svg(
        "Apace concept E — Open a",
        "A geometric lowercase a with a tangent bowl-to-stem join and a clean lower-right aperture.",
        body,
    )


SYMBOLS = {
    "a-exit-a": (symbol_a, False, "translate(30 42) scale(0.70)"),
    "b-open-frame": (symbol_b, False, "translate(30 42) scale(0.70)"),
    "c-fanout": (symbol_c, False, "translate(30 32) scale(0.75)"),
    "d-verified-route": (symbol_d, False, "translate(22 26) scale(0.80)"),
    "e-open-a": (symbol_e, True, "translate(26 33) scale(0.74)"),
}


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    for stem, (builder, notch, transform) in SYMBOLS.items():
        symbol = builder()
        with open(OUT / f"{stem}.svg", "w", encoding="utf-8") as fh:
            fh.write(symbol)
        inner = symbol.split("<desc", 1)[1].split("</desc>", 1)[1].rsplit("</svg>", 1)[0].strip()
        lock = lockup(inner, bool(notch), transform)
        with open(OUT / f"{stem}-lockup.svg", "w", encoding="utf-8") as fh:
            fh.write(lock)
        print("wrote", OUT / f"{stem}.svg", "+ lockup")


if __name__ == "__main__":
    main()
