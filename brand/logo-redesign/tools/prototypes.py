#!/usr/bin/env python3
"""Scratch prototypes for the seam-free second pass of the Apace marks."""

from __future__ import annotations

import math
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "prototypes"
INK = "#111111"


def n(v: float) -> str:
    s = f"{v:.2f}".rstrip("0").rstrip(".")
    return "0" if s == "-0" else s


def pt(cx: float, cy: float, r: float, deg: float) -> tuple[float, float]:
    a = math.radians(deg)
    return cx + r * math.cos(a), cy + r * math.sin(a)


def sector(cx: float, cy: float, outer: float, inner: float, start: float, end: float) -> str:
    span = end - start
    large = 1 if span > 180 else 0
    ox1, oy1 = pt(cx, cy, outer, start)
    ox2, oy2 = pt(cx, cy, outer, end)
    ix1, iy1 = pt(cx, cy, inner, start)
    ix2, iy2 = pt(cx, cy, inner, end)
    return (
        f"M{n(ox1)} {n(oy1)} A{n(outer)} {n(outer)} 0 {large} 1 {n(ox2)} {n(oy2)} "
        f"L{n(ix2)} {n(iy2)} A{n(inner)} {n(inner)} 0 {large} 0 {n(ix1)} {n(iy1)} Z"
    )


def svg(body: str, view_box: str = "0 0 256 256") -> str:
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{view_box}" '
        f'width="{view_box.split()[2]}" height="{view_box.split()[3]}">\n{body}\n</svg>\n'
    )


def bulb_neck(x0: float, cy: float, half: float, cx: float, r: float, fillet: float) -> str:
    """Horizontal bar from x0 to a round node centered at (cx, cy) with tangent fillets."""
    top = cy - half
    bottom = cy + half
    fy_top = top - fillet
    fy_bottom = bottom + fillet
    dy = cy - fy_top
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


def proto_a() -> str:
    body = (
        f'  <g fill="{INK}">\n'
        f'    <path d="{bulb_neck(58, 156, 14, 214, 22, 8)}"/>\n'
        "  </g>\n"
        f'  <path d="M34 208 L92 48 L150 208" fill="none" stroke="{INK}" stroke-width="28" '
        'stroke-linecap="round" stroke-linejoin="round"/>'
    )
    return svg(body)


def proto_b1() -> str:
    # Closed rounded-square ring; the top-right corner swells into a fused node.
    body = (
        f'  <rect x="50" y="50" width="156" height="156" rx="40" fill="none" '
        f'stroke="{INK}" stroke-width="28"/>\n'
        f'  <circle cx="202" cy="54" r="26" fill="{INK}"/>'
    )
    return svg(body)


def proto_b2() -> str:
    # Open rounded square whose right side rises into a fused knob with tangent fillets.
    body = (
        f'  <path d="M128 50 H86 A40 40 0 0 0 46 90 V166 A40 40 0 0 0 86 206 H162 '
        f'A40 40 0 0 0 202 166 V112" fill="none" stroke="{INK}" stroke-width="28" '
        'stroke-linecap="round" stroke-linejoin="round"/>\n'
        f'  <path d="{top_bulb_neck(202, 114, 14, 86, 23, 7)}" fill="{INK}"/>'
    )
    return svg(body)


def proto_b3() -> str:
    # Pure open frame; no dot, just a clean aperture.
    body = (
        f'  <path d="M128 50 H90 A40 40 0 0 0 50 90 V166 A40 40 0 0 0 90 206 H166 '
        f'A40 40 0 0 0 206 166 V104" fill="none" stroke="{INK}" stroke-width="28" '
        'stroke-linecap="round" stroke-linejoin="round"/>'
    )
    return svg(body)


def proto_b4() -> str:
    # Open frame whose right edge flows into a larger node via a curved neck.
    body = (
        f'  <path d="M132 50 H90 A40 40 0 0 0 50 90 V166 A40 40 0 0 0 90 206 H166 '
        f'A40 40 0 0 0 206 166 V146 C206 120 196 106 180 96" fill="none" stroke="{INK}" '
        'stroke-width="28" stroke-linecap="round" stroke-linejoin="round"/>\n'
        f'  <circle cx="170" cy="88" r="25" fill="{INK}"/>'
    )
    return svg(body)


def proto_c1() -> str:
    beams = []
    for deg in (-37.5, -15, 15, 37.5):
        x, y = pt(68, 128, 142, deg)
        beams.append(f'    <path d="M68 128 L{n(x)} {n(y)}"/>')
    body = (
        f'  <g fill="none" stroke="{INK}" stroke-width="28" stroke-linecap="round">\n'
        + "\n".join(beams)
        + "\n  </g>\n"
        f'  <circle cx="68" cy="128" r="31" fill="{INK}"/>'
    )
    return svg(body)


def proto_c2() -> str:
    # One source flowing into four parallel rails through tangent cubic elbows.
    rails = []
    for y in (56, 104, 152, 200):
        rails.append(
            f'    <path d="M68 128 C106 128 112 {y} 154 {y} H206"/>'
        )
    body = (
        f'  <g fill="none" stroke="{INK}" stroke-width="24" stroke-linecap="round">\n'
        + "\n".join(rails)
        + "\n  </g>\n"
        f'  <circle cx="66" cy="128" r="31" fill="{INK}"/>'
    )
    return svg(body)


def proto_c3() -> str:
    # Rounded-square source dock + four parallel rails; sum of tangent lanes.
    rails = []
    for y in (56, 104, 152, 200):
        rails.append(f'    <path d="M68 128 C108 128 114 {y} 156 {y} H208"/>')
    body = (
        f'  <g fill="none" stroke="{INK}" stroke-width="24" stroke-linecap="round">\n'
        + "\n".join(rails)
        + "\n  </g>\n"
        f'  <rect x="36" y="98" width="60" height="60" rx="17" fill="{INK}"/>'
    )
    return svg(body)


def proto_d() -> str:
    # Continuous route: rounded square origin -> smooth 45-degree check -> fused node.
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
    return svg(body)


def proto_e() -> str:
    bowl = sector(128, 128, 84, 56, 72, 360)
    body = (
        f'  <g fill="{INK}">\n'
        f'    <path fill-rule="evenodd" d="{bowl}"/>\n'
        '    <rect x="184" y="48" width="28" height="160"/>\n'
        "  </g>"
    )
    return svg(body)


PROTOS = {
    "a": proto_a,
    "b1": proto_b1,
    "b2": proto_b2,
    "b3": proto_b3,
    "b4": proto_b4,
    "c1": proto_c1,
    "c2": proto_c2,
    "c3": proto_c3,
    "d": proto_d,
    "e": proto_e,
}


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    cards = []
    for name, builder in PROTOS.items():
        markup = builder()
        with open(OUT / f"{name}.svg", "w", encoding="utf-8") as fh:
            fh.write(markup)
        cards.append(
            f'<figure><div class="box">{markup}</div><figcaption>{name.upper()}</figcaption></figure>'
        )
    html = (
        "<!doctype html><meta charset='utf-8'>"
        "<style>"
        "body{margin:0;padding:24px;background:#fff;font:700 16px system-ui;color:#111}"
        ".grid{display:grid;grid-template-columns:repeat(5,1fr);gap:16px}"
        "figure{margin:0;border:1px solid #e4e4e4;border-radius:14px;padding:14px;background:#fff}"
        ".box{aspect-ratio:1;display:grid;place-items:center}"
        ".box svg{width:100%;height:100%}"
        "figcaption{text-align:center;color:#666;font-weight:600}"
        "</style><div class='grid'>" + "".join(cards) + "</div>"
    )
    with open(OUT / "sheet.html", "w", encoding="utf-8") as fh:
        fh.write(html)
    print("wrote", OUT / "sheet.html")


if __name__ == "__main__":
    main()
