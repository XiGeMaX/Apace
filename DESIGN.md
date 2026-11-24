---
name: Apace快速隧道
description: A calm signal ledger for temporary public links.
colors:
  ground: "#e6e9e3"
  ground-deep: "#d8ded8"
  surface: "#f7f8f4"
  surface-solid: "#fbfcf8"
  surface-press: "#eef1ec"
  ink: "#17343f"
  ink-soft: "#52676c"
  ink-faint: "#66797b"
  line: "#c9d1cb"
  line-strong: "#aab7b1"
  teal: "#087f75"
  teal-dark: "#00675f"
  teal-soft: "#d9eeea"
  amber: "#955500"
  amber-soft: "#f4e6cb"
  red: "#ad3732"
  red-soft: "#f3dcda"
  focus: "#2e6d9f"
materials:
  chrome: "rgba(242, 245, 240, 0.68)"
  surface: "rgba(251, 252, 248, 0.72)"
  raised: "rgba(255, 255, 253, 0.86)"
  floating: "rgba(248, 250, 246, 0.9)"
  field: "rgba(255, 255, 252, 0.9)"
  scrim: "rgba(18, 39, 46, 0.26)"
typography:
  headline:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "29px"
    fontWeight: 710
    lineHeight: 1.12
    letterSpacing: "0em"
  title:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "16px"
    fontWeight: 680
    lineHeight: 1.3
    letterSpacing: "0em"
  body:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.45
    letterSpacing: "0em"
  label:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "11.5px"
    fontWeight: 600
    lineHeight: 1.35
    letterSpacing: "0em"
  machine:
    fontFamily: '"SFMono-Regular", "Cascadia Code", "Liberation Mono", "Roboto Mono", monospace'
    fontSize: "11.5px"
    fontWeight: 540
    lineHeight: 1.4
    letterSpacing: "0em"
rounded:
  xs: "4px"
  sm: "6px"
  control: "8px"
  surface: "12px"
  panel: "18px"
  pill: "999px"
spacing:
  micro: "3px"
  compact: "7px"
  group: "12px"
  block: "17px"
  section: "24px"
  view: "34px"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.surface-solid}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0 13px"
    height: "36px"
  button-primary-hover:
    backgroundColor: "#234853"
    textColor: "{colors.surface-solid}"
    rounded: "{rounded.control}"
  button-secondary:
    backgroundColor: "{materials.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0 13px"
    height: "36px"
  input:
    backgroundColor: "{materials.field}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.sm}"
    padding: "8px 10px"
    height: "40px"
  status-live:
    backgroundColor: "{colors.teal-soft}"
    textColor: "{colors.teal-dark}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    padding: "0 9px"
    height: "26px"
  status-warn:
    backgroundColor: "{colors.amber-soft}"
    textColor: "{colors.amber}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    padding: "0 9px"
    height: "26px"
  status-error:
    backgroundColor: "{colors.red-soft}"
    textColor: "{colors.red}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    padding: "0 9px"
    height: "26px"
  nav-item:
    backgroundColor: "transparent"
    textColor: "{colors.ink-soft}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0 11px"
    height: "42px"
  nav-item-active:
    backgroundColor: "{materials.raised}"
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0 11px"
    height: "42px"
---

# Design System: Apace快速隧道

## Overview

**Creative North Star: "Signal Ledger"**

Signal Ledger treats the application as an instrument for reading and steering
a live network. Its structure is schematic rather than promotional: a stable
navigation rail frames a broad working plane, and each tunnel reads as a chain
from one local origin through up to four providers to independent public
endpoints.

The system is deliberately quiet at rest. Mineral neutrals establish the field,
ink blue carries structure, and teal appears only when a live signal deserves
attention. Amber and red are reserved for risk and failure. Density is useful
here, but it must remain aligned and scannable rather than ornamental.

Depth comes from a small material vocabulary rather than decorative glass.
The navigation rail is a blur-heavy chrome layer, provider and log ledgers are
single work surfaces, each collapsible tunnel is its own quiet work surface,
controls are light tactile layers, and drawers, dialogs, select panels, and
toasts are thicker floating materials with bright top edges.

Motion is short, physical, and state-driven. Controls answer on press; the edit
sheet follows one spatial path; live signals settle without celebratory bounce.
Reduced motion, reduced transparency, and higher contrast have explicit
fallbacks.

In the tunnel drawer, static hosting uses one dashed drop region, an internal
file ledger, and a hairline upload meter. Uploaded files are shown as operational
inventory, not as nested cards or decorative progress rings.

**Key Characteristics:**

- Schematic navigation rail and broad ledger rows.
- Mineral ground, ink structure, teal live state, amber/red faults.
- Compact system typography with mono reserved for URLs and machine values.
- Spaced collapsible tunnel surfaces, hairline separators, and layered materials
  instead of card grids.
- Immediate press feedback, materializing floating layers, and no marketing
  composition.

## Colors

The palette behaves like an instrument panel: low-chroma mineral surfaces,
high-contrast ink structure, and rarity-controlled semantic accents.

### Primary

- **Ink Structure**: The primary action, active text, and structural emphasis.
- **Live Teal**: Online state, positive health, focus-adjacent affordances, and
  links that are safe to use.

### Secondary

- **Attention Amber**: Degraded state, demo labeling, and warnings that require
  inspection without implying a hard failure.
- **Fault Red**: Failed health, destructive actions, and validation errors.

### Neutral

- **Mineral Ground**: The main window field and calm background.
- **Deep Mineral**: Structural separation beneath translucent chrome.
- **Chrome Material**: Sidebar and top navigation, with controlled blur and
  saturation.
- **Work Surface**: Tunnel, provider, API, and log regions that organize dense
  information without becoming interchangeable cards.
- **Floating Material**: Drawers, dialogs, and transient feedback that genuinely
  sit above the working plane.
- **Soft Ink / Faint Ink**: Secondary copy, labels, and metadata.
- **Hairline / Strong Hairline**: Boundaries that organize information without
  turning the interface into a set of cards.

**The Semantic Rarity Rule.** Teal, amber, and red communicate state; they are
never decorative fills or generic accents.

## Typography

**Display Font:** Platform system sans
**Body Font:** Platform system sans
**Label/Mono Font:** Platform monospace

**Character:** Familiar platform text keeps a Chinese-first technical tool
legible and direct. Mono appears only where alignment or literal machine syntax
matters.

### Hierarchy

- **Headline** (710, 29px, 1.12): View titles only.
- **Title** (680, 16px, 1.3): Tunnel names, provider names, and compact section
  headings.
- **Body** (400, 14px, 1.45; 11.5–13px in dense UI): Instructions, descriptions,
  and log text.
- **Label** (600, 11.5px, 1.35): Controls, status marks, and field labels.
- **Machine** (540, 11.5px, tabular numerals): URLs, ports, versions, latency,
  hashes, and timestamps.

**The Machine-Value Rule.** Monospace is evidence of a literal value, never a
costume for technical atmosphere.

**The Zero-Tracking Rule.** Interface text uses `letter-spacing: 0`; hierarchy
comes from size, weight, color, and leading rather than synthetic tracking.

## Layout

The desktop shell uses a 220px sticky navigation rail and a fluid working plane
capped at 1240px. The main area scrolls independently. At 900px the rail narrows
to 196px; at 720px it becomes a top navigation band; at 460px the navigation
labels collapse while accessible names remain.

Views use full-width bands separated by 1px rules. Provider and log regions own
one material surface; their rows are divided internally instead of each becoming
a card. Tunnels break that surface into spaced disclosure panels with a fixed
16px safety gap because their collapsed and expanded states are independent.
Dense groups use 3–12px internal rhythm, blocks use 17–24px, and view framing
uses 34px with extra bottom room for scrolling.

**The Ledger-Not-Cards Rule.** Information belongs in aligned rows and bands.
Independent accordion units may own a surface, but generic content must not be
chopped into a repeated card grid.

## Elevation & Depth

Depth is material-led. A larger functional region reads as thicker through a
combination of translucency, blur, a bright inner edge, and one restrained
shadow. Rows inside that region do not receive individual shadows.

### Shadow Vocabulary

- **Control** (`inset top highlight + 0 4px 16px rgba(17, 43, 51, 0.06)`):
  Lifts secondary buttons and compact framed controls.
- **Work surface** (`inset top highlight + 0 20px 54px rgba(17, 43, 51, 0.1)`):
  Separates ledger and log regions from the mineral field.
- **Floating surface** (`inset top highlight + 0 30px 88px rgba(17, 43, 51, 0.24)`):
  Lifts drawers, dialogs, and transient feedback.

**The Material Weight Rule.** Light material never stacks on light material.
Controls inside a floating surface use near-solid fields, and each region uses
only one translucent layer.

## Shapes

The radius scale is fixed: 4px for tiny indicators, 6px for fields, 8px for
buttons and icon actions, 12px for grouped surfaces, notices, select panels, and
toasts, 18px for major ledger regions, disclosure panels, and floating panels,
and 999px for status pills and switches. Ledger rows share the radius of their
parent surface rather than receiving their own.

Borders are one pixel and low contrast. Active ledger rows gain one 1px teal
top rule, not a colored side stripe.

## Components

### Buttons

- **Shape:** 8px control radius; 36px default height and 32px compact height.
- **Primary:** Ink material with a subtle top-light gradient, instrument-white
  text, and 13px horizontal padding.
- **Hover / Focus:** Primary deepens to `#234853`; secondary surfaces brighten;
  every focus target receives a 2px blue outline with a 3px offset.
- **Press:** Scale to `0.975` on pointer-down; reduced motion removes the scale.
- **Secondary / Text / Danger:** Hairline outline, quiet text treatment, or red
  destructive text; all share the same control radius.

### Chips

- **Style:** Hairline status pill with a 6px semantic dot and explicit text.
- **State:** Teal for healthy/live, amber for usable/degraded attention, red for
  failure. Color never replaces the written state.

### Inputs / Fields

- **Style:** 40px minimum height, near-solid field material, hairline border,
  inset top light, and 6px radius.
- **Focus:** Border shifts to focus blue and gains a restrained 2px translucent
  ring.
- **Validation:** Text failures use fault red; disabled controls reduce opacity
  and retain the pointer prohibition.

### Select

- **Trigger:** 40px field material with the shared 6px radius, explicit label,
  single-line value, and a rotating Lucide chevron.
- **Panel:** Teleported floating material with 12px radius, 32px blur, and a
  viewport-aware anchor that opens above or below the trigger as space allows.
- **Options:** Two-line rows for label and supporting detail; active and selected
  states use raised material, a check mark, and programmatic
  `aria-activedescendant`.
- **System Chrome:** Native `<select>` and `<option>` menus are not rendered in
  feature views.

### Toast

- **Queue:** The store and view layer both cap the visible deck at the newest five
  messages.
- **Material:** A deep translucent layer with a 44px blur, saturation and
  contrast lift, a short inner top-light line, tone-specific icon badges and
  mist, and a contact plus diffusion shadow. Reduced-transparency and
  high-contrast modes use solid surfaces and borders.
- **Layout:** Fixed 380px width, 74px minimum height, icon/copy/close columns,
  one-line title, and a three-line detail clamp. Older notices sit behind newer
  ones with only their title area exposed; the newest notice is fully visible in
  front. Opacity steps down through the deck from 1 to 0.93, 0.84, 0.74, and
  0.64 as depth increases; hover or keyboard focus restores a card to full
  opacity.
- **Motion:** New entries materialize from the lower right, overlap the previous
  notice by a controlled 26px on desktop and 20px on mobile, and move the deck
  without changing reading order.

### Navigation

- Desktop uses a blur-heavy chrome rail with icon and label. Active state uses a
  raised material, hairline, and compact shadow.
- At 720px it becomes a horizontal top band; at 460px labels visually collapse
  to icons while `aria-label` and `title` preserve the accessible name.

### Tunnel Ledger

Each tunnel is an independent disclosure panel separated by 16px from the next.
The compact header keeps name, aggregate state, local URL, route count, provider
marks, and online count visible at rest. Expanding a panel reveals one local
origin fanning out into a compact route rail. Every configured provider exposes
its public link, run state, health score, recency, copy, QR, and route-level
health action in one scan path. The teal top rule marks an active profile;
provider routes retain independent semantic state.

### Drawer and QR Dialog

The edit drawer enters from the right at 520px wide and becomes full width below
720px. The QR dialog is centered over a dimmed, blurred field. Both use
floating material with a bright edge, spring from their presentation position,
lock background scroll, trap focus, restore focus on close, and become
cross-fades under reduced motion. Tunnel provider routes are assembled
explicitly: choose one provider from the shared select, add it to the route list,
and remove entries individually. A new tunnel starts with no route and cannot be
saved until at least one is added.

## Do's and Don'ts

### Do:

- **Do** preserve the 220px rail, ledger rows, and full-width hairline bands.
- **Do** reserve teal for live/healthy, amber for attention, and red for faults.
- **Do** use the shared `frontend/src/ui` primitives for every user-facing
  button, icon action, field, select, switch, segmented control, and check row.
- **Do** keep collapsed tunnels useful at a glance and separated by 16px.
- **Do** keep toast decks bounded to five entries with stable copy dimensions.
- **Do** use `var(--radius-*)`, `var(--material-*)`, and motion tokens from
  `frontend/src/styles.css`.
- **Do** use tabular mono for URLs, versions, latency, and timestamps.
- **Do** provide hover, focus, active, disabled, loading, error, and empty states.
- **Do** keep overlays interruptible in placement and reduced-motion safe.

### Don't:

- **Don't** build the application from repeated interchangeable cards or let
  disclosure surfaces collapse back into an undifferentiated ledger block.
- **Don't** use decorative gradient washes, orbs, marketing heroes, or
  ornamental glow.
- **Don't** use color as the only status signal.
- **Don't** use system-sans display treatments at landing-page scale.
- **Don't** give every row an individual shadow or stack light translucent
  surfaces.
- **Don't** style raw buttons, inputs, or selects inside feature components when
  a shared UI primitive exists.
