# Apace logo redesign — round 2 (refined)

Status: **C · 四路 / Manifold selected**. The production identity, colour
system, app icons, lockups, usage guidelines and application mockups now live
in `brand/logo/`. This directory remains the archive of the five exploration
directions and the round-2 refinement work.

Round-1 feedback applied: **no seams or hairline gaps, no arbitrary sharp
corners, and transitions must feel natural**. Every mark is now one continuous
silhouette. Floating dots are gone; joins use tangent fillets or continuous
arcs; the wordmark’s letter joins were rebuilt the same way.

## Brief used for this round

- Product: Apace 快速隧道 — a local-first control desk for temporary public
  links across four tunnel providers.
- Audience: developers and technical operators.
- Brand character: precise, calm, light, explicit, in control.
- Visual reference: the current frontend-kit v2 interface, not the older
  dark-header UI. The current shell uses a cool grey ground (`#e9eef1`), white
  glass surfaces, 12–22 px radii, blue primary actions (`#2367c9`), live teal
  (`#087a5b`), and quiet rounded-stroke icons.
- Because the current UI has no persistent brand lockup in its chrome, the
  identity has to work first as a 16–32 px app/favicon mark and second as a
  README, release, and documentation lockup.

## Concepts

| Letter | Mark | Type | One-line idea |
| --- | --- | --- | --- |
| A | 出口 A · Exit A | Letterform | The crossbar of the A flows through tangent fillets into a fused round node. |
| B | 开窗 · Open Frame | Negative-space / abstract | A rounded frame opens at the top right; its side rail swells into a fused knob. |
| C | 四路 · Manifold | Abstract / systemic | A rounded-square source curves through tangent elbows into four parallel rails. |
| D | 通检 · Verified Route | Symbol | A continuous rounded path leaves a local square, dips through a check, and swells into a node. |
| E | 字标 · Open a | Wordmark-led / letterform | Circular lowercase `apace`; each `a` joins its stem tangentially and opens cleanly at lower right. |

Selected direction: **C · 四路 / Manifold**. It maps directly to the product’s
defining structure—one local configuration branching into four parallel
providers—and survives 16 px with a simplified optical master. The production
geometry slightly increases the lane spacing and centers the mark exactly on
the 256-unit grid; see `docs/BRAND_GUIDELINES.md`.

## Files

- `concept-overview.png` / `.svg` — greyscale overview sheet for selection.
- `preview.html` / `.png` — full size ladder, pixel tests, backgrounds, and
  one-colour/reversed checks for all five marks.
- `concepts/a-exit-a.svg` … `e-open-a.svg` — symbol masters (black first,
  256 × 256 viewBox).
- `concepts/*-lockup.svg` — symbol + custom lowercase `apace` wordmark
  (800 × 256 viewBox, no live text).
- `renders-white/` — flat PNG renders on white for quick comparison.
- `renders/` and `renders-lockups/` — transparent-background working renders.
- `tools/build_concepts.py` — reproducible concept builder (geometry, custom
  wordmark paths, lockups).
- `prototypes/` and `tools/prototypes.py` — scratch variants from the
  refinement pass, kept for reference and not part of the five options.

## Construction notes

- The wordmark is constructed from geometric paths and shapes. It uses no
  font files or `<text>`, so there is no font-licensing dependency.
- Concept A, B, C and D use stroke attributes for their constant-width runs;
  all swelling nodes and fillets are already filled paths, and the wordmark is
  entirely filled. The selected direction will be expanded to fully filled
  outlines in the final kit.
- The overview sheet stays greyscale so selection is based on form, not colour
  taste. The current UI’s blue and live teal are the intended starting point
  for the chosen direction’s palette.
- No trademark clearance has been performed. A professional search is
  recommended before public rollout.

## Rebuild / test

```bash
python3 brand/logo-redesign/tools/build_concepts.py
python3 /Users/xigemax/.agents/skills/logo-design/scripts/svg_audit.py \
  brand/logo-redesign/concepts/*.svg
```

The concept audit reports only intentional stroke usage and optical-centring
notes (the heuristic ignores round stroke caps); all ten concept files score
97–100, and none contain live text, rasters, gradients, filters, masks, or
clip paths.
