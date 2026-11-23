---
version: 1
slug: "frontend-src-app-vue"
primary_target: "frontend/src/App.vue"
related_targets: []
---

# Tunnel Console

Mode: Operate

Scope: the application shell and its five primary surfaces: Tunnels,
Providers, Logs, API, and Settings.

Audience and job: developers and technical operators need to reach a working
public URL quickly, then verify, copy, replace, or stop it without losing the
underlying tunnel profile.

Success: the active tunnel and its health are obvious at a glance; a new tunnel
takes only the essential fields; copying, QR display, link refresh, provider
change, core maintenance, and API setup are reachable without leaving the app.

Constraints: no marketing composition, no Element Plus, no remote QR service,
no duplicated business logic between Wails and REST.

## Direction contract

THESIS: A calm signal ledger for temporary public links; it refuses the generic
dashboard pattern of KPI tiles above interchangeable cards.

OWN-WORLD: Pale mineral ground, ink-blue structure, restrained teal live state,
amber and red only for faults, compact system typography, mono only for URLs and
machine values, 6-8 px controls, hairline separators, and a persistent schematic
navigation rail.

STORY: The user reads a tunnel as a chain from local origin through a provider
to a public endpoint, acts on that chain, and sees health settle in place.

FIRST VIEWPORT: A 220 px navigation rail frames a broad working plane. The
tunnel list owns the surface, with the primary create action fixed at the top
right. The first running row exposes the route rail, public URL, copy action,
health score, latency, and refresh/stop controls without horizontal hunting.

SIGNATURE INTERACTION: Every control answers on pointer-down. Tunnels enter and
leave through their live route rail, and the edit sheet travels in and out from
the right along one interruptible path; reduced-motion turns those travels into
short cross-fades.

FORM: code-led Operate surface, pinned by the user's words "canvas-design 定基调"
and "apple-design 设计交互动效"; seed: none (pinned).

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
