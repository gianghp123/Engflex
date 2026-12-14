# Articulation — engclaw-exact replica (spec D12)

Copied from `pikann/engclaw` @ `1afe29e` (GPL-3.0) for this **private,
never-published graduation project**. The human explicitly waived the licence
boundary for these articulation assets/code; provenance stays here and in
every file header for the report.

## Files

| File | Source |
|---|---|
| `visemes.ts` | `lib/viseme.ts` (VISEMES, COMPOUNDS, durations, `ipaPhones` helpers) |
| `poses.ts` | `lib/articulation.ts` (13-key pose table, paths, frames) |
| `mouth-sync.ts` | `lib/mouth-sync.ts` minus the `lineSounds` phonemizer bridge |
| `tongue.tsx` | `components/tongue.tsx`; only colour classes → scoped `--art-*` attributes |
| `articulation-view.tsx` | `components/articulation-view.tsx` |
| `../../assets/mouths/*.png` | HunanBean CMU39 stills + `rest.png` (41 files) |

Geometry, stroke widths (3/2/1.5), 112 px mouth, 144×112 tongue, 6 px radius,
8 px gap, tween 60 ms, `MIN_LEAD=150`/`REPLAY_LEAD=350`/`AFTER=400`/
`MIN_REPLAY=900`, 4 % silence trim and the pose table are unchanged.

## Look

`articulation.css` scopes engclaw's own oklch tokens (light and `.dark`) so the
widget does not inherit engflex's indigo theme:

- foreground `oklch(0.24 0.02 220)`, card `#fff`, background
  `oklch(0.985 0.005 190)`, primary `oklch(0.525 0.0895 195.8)`, border
  `oklch(0.92 0.01 190)`.
- rose-300/400/500 `oklch(0.81 0.117 11.638)` / `oklch(0.712 0.194 13.428)` /
  `oklch(0.645 0.246 16.439)`.
- dark: background `oklch(0.19 0.015 200)`, foreground
  `oklch(0.96 0.008 190)`, card `oklch(0.23 0.018 200)`, primary
  `oklch(0.74 0.1 190)`, border `oklch(1 0 0 / 10%)`.

## Quirks / acceptance

- Unknown phones degrade to `rest`; `mouthSrc` falls back to `rest.png`.
  `ɔ` **does** exist in the map (`→ AO`); the plan's earlier "lone ɔ" note is
  stale. `clean()` strips length/stress marks (`iː → i`).
- Acceptance screenshots (shipped widget, light/dark) live under
  `docs/superpowers/art-articulation-app-*.png`; the reference preview is
  `.superpowers/brainstorm/1066850-1797209885/content/engclaw-exact-preview-v2.html`.
- Run `pnpm check:articulation` to verify all 40 visemes + `rest.png`.
