# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

A no-framework, no-bundler single page built on the frontend-kit v2.0.0 kit
(glass surfaces, spring motion, QL0-3 quality tiers, WebGL dot-matrix stage) with
a local byte-mode QR encoder; Go, Wails v3, and SQLite for the desktop runtime;
an embedded Go HTTP service for local REST and MCP integrations.

## Users

Developers and technical operators working on a laptop or workstation who need
to expose a local HTTP service through a temporary public URL without
configuring a reverse proxy.

## Product Purpose

Apace creates, monitors, copies, and replaces temporary HTTP tunnel links. It
keeps the local target and health configuration durable while allowing the
public provider and generated URL to change. Success means a user can move from
a running local service to a usable, trustworthy public link in seconds and can
tell whether that link is currently healthy.

## Positioning

One local-first control plane for five temporary tunnel providers, with the
same persistent tunnel profile across provider changes, automatic local/public
health verification, local QR generation, and both desktop and authenticated
REST access.

## Operating Context

Users run the tool repeatedly alongside local development servers, terminals,
API clients, and automation scripts. The desktop application is the only product
entry point; users can enable its local REST and MCP endpoints from Settings for
automation. Temporary providers have no SLA, so the interface must state
failures plainly and never imply that a tunnel is healthy solely because its
process is still alive.

## Capabilities and Constraints

- Cloudflare Quick Tunnel is the default and first-priority provider.
- localtunnel, Serveo, localhost.run, and srv.us are also supported.
- One local target can run all five providers at the same time, with an
  independent public URL, run state, health result, copy action, and QR code for
  each route.
- Cloudflare uses a managed official `cloudflared` binary that can be checked,
  updated, selected from disk, and rolled back.
- Tunnels persist their name, local URL, provider set, health path, interval,
  and expected status range in SQLite.
- Users can start missing routes, stop all routes, disable a profile, refresh
  every public link, or replace the provider set.
- Public URLs can be copied with one action and rendered as a downloadable QR
  code entirely on the local machine.
- Health checks probe both the local target and public URL at startup and on an
  interval. Three consecutive public failures mark a run degraded without
  silently reconnecting it.
- REST is versioned under `/api/v1`, authenticated with a bearer token, disabled
  by default, and enabled by the user from desktop Settings.
- The embedded HTTP service uses the same application service and SQLite store
  as the desktop interface.
- macOS, Windows, and Linux are supported. Release artifacts are unsigned and
  macOS builds are not notarized; checksums and platform warnings are required.
- Named Cloudflare tunnels, custom domains, account login, TCP/UDP tunnels,
  cloud sync, and a remote browser administration portal are outside this
  product.

## Brand Commitments

The product name is `Apace快速隧道`. The interface is Chinese-first, with
provider names and technical values preserved in their native form. The user
pinned the visual foundation to `canvas-design` and motion behavior to
`apple-design`; no mascot, stock illustration, or third-party hosted QR service
is part of the identity.

## Evidence on Hand

No customer testimonials, benchmarks, partner claims, or provider SLAs exist
and none may be invented. The provider implementations and REST contract in
this repository are the current source of truth.

## Product Principles

1. Show the live path, not just a status badge.
2. Make repeated operations faster than first-time setup.
3. Keep public exposure explicit and user-controlled.
4. Preserve the tunnel profile while links and providers change.
5. Treat third-party availability as uncertain and observable.

## Accessibility & Inclusion

The interface must support keyboard-only operation, visible focus, named icon
buttons, text labels in addition to color, reduced motion, reduced transparency,
and higher contrast preferences. Core workflows must remain usable at the
documented 900 x 620 minimum window and at 1440 px desktop width.
