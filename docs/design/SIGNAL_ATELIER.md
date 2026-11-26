# Signal Atelier

Signal Atelier is the discipline of making invisible movement legible without
turning it into spectacle. Form begins with a quiet structural spine and a broad
working field. Shapes are architectural rather than ornamental: straight rails,
precise cuts, repeated ticks, and panels whose edges feel machined. Space is not
left empty by accident; it is calibrated so that a single live mark can carry
attention across an otherwise silent surface.

Color behaves as instrumentation. Mineral whites hold the working plane, deep
ink establishes load-bearing structure, and a restrained mineral teal marks a
healthy path. Blue is reserved for focus and deliberate transition, while amber
and fault red appear only where uncertainty requires action. Material weight is
expressed through opacity, edge light, and a shallow shadow; never through
decorative haze. Every chromatic decision should read as the result of
painstaking calibration.

Scale and rhythm come from accumulated observation. Thin rules repeat at useful
intervals, short status ticks form a readable pulse, and type changes size only
when hierarchy genuinely changes. Machine values are set in a narrow monospaced
voice, while human instructions remain quiet and familiar. The composition
should reward sustained viewing: first the whole route reads at a glance, then
individual endpoints, timestamps, and exceptions become visible without
competing for the same instant of attention.

Composition is asymmetric but balanced. A dark navigation rail gives the eye a
stable origin; the working plane opens to the right with generous top clearance
and a disciplined content measure. Controls cluster near the data they affect.
Transient layers emerge from the edge or the source that caused them, preserving
spatial memory. Nothing floats merely to look lighter, and no surface is stacked
on another without a clear hierarchy.

Motion is treated as material behavior. A press lands immediately, a page change
crossfades without collapsing the scrollable frame, and a disclosure unfolds
from its own boundary. The hand should never lose its place because the
interface changed its mind. Reduced-motion states preserve causality through
short opacity shifts, while reduced-transparency and increased-contrast states
replace fragile glass with solid, legible surfaces.

The final work must feel meticulously crafted, labored over with care, and
produced by someone at the absolute top of their field. That standard lives in
the alignment of a status rail, the exact weight of a divider, the delay before
a tooltip, and the absence of one unnecessary mark. Master-level execution is
not an overlay added at the end; it is the cumulative result of countless small
refinements made in service of clarity.

## Design Plan

### Color

- `--ground: #edf0ec` — cool mineral paper for the working field.
- `--surface-solid: #f9faf7` — near-white operational surface.
- `--ink: #102a32` — deep blue-green structure and primary action.
- `--teal: #087f75` — healthy route, live signal, safe affordance.
- `--blue: #2d67c7` — keyboard focus and deliberate transition.
- `--amber: #9a5a12` — uncertainty or degraded route.
- `--red: #ab3f3b` — failure and destructive action.

### Type

- System sans for Chinese-first interface copy, labels, and headings.
- System monospace for URLs, ports, timestamps, versions, and hashes.
- Headings use weight and leading rather than synthetic letter spacing.

### Layout

```text
┌──────────────┬──────────────────────────────────────────────┐
│ dark rail    │ view header + operational summary            │
│              ├──────────────────────────────────────────────┤
│ active route │ stable scroll frame                          │
│ navigation   │   signal strip                              │
│              │   route ledgers                             │
│ local status │   actions aligned to the affected route      │
└──────────────┴──────────────────────────────────────────────┘
```

Content is left-aligned with a broad reading measure. Long settings surfaces
use an internal section navigator instead of one uninterrupted vertical column.
At compact widths the rail becomes a top navigation band while the scroll frame
and route semantics remain unchanged.

### Principles

- Make routes readable as evidence, not decoration.
- Keep one stable scroll plane across tab changes.
- Use motion to explain origin and consequence.
- Preserve density while increasing contrast and scan speed.
- Let one live signal carry attention; keep everything else quiet.
