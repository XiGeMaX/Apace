# Apace logo

The selected Apace logo is **Signal Ledger / 信号账本**: three compact signal
columns preserve continuity with the previous mark, while the taller teal
center column carries the live route state.

## Files

- `source/apace-logo.svg`: editable 1024-unit master source.
- `source/apace-logo@16.svg`: simplified source used for the 16px export.
- `exports/apace-logo/`: 16, 24, 32, 48, 64, 128, 256, 512, and 1024px SVGs.
- `scripts/export-logos.mjs`: rebuilds exports, the manifest, and browser assets.

The export script also writes:

- `frontend/public/apace-logo.svg` for the sidebar lockup.
- `frontend/public/favicon.svg` for the browser tab.

## Palette

| Token | Value |
| --- | --- |
| Ink | `#102a32` |
| Ivory | `#f0f6f3` |
| Teal | `#087f75` |

Rebuild:

```bash
node brand/logo/scripts/export-logos.mjs
```
