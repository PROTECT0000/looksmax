# Looksmax frontend

SvelteKit SPA (Svelte 5 runes, Tailwind v4, adapter-static). The Go binary serves `build/`.

```sh
npm run dev      # http://localhost:5174, proxies /api to :8090
npm run check    # svelte-check (must be 0 errors, 0 warnings)
npm run build
```

## Mock backend (dev only)

`VITE_MOCK=1 npm run dev` serves every API call from `src/lib/api/mock.ts`, so screens can be viewed without the backend.
It is never part of a production build. In the browser console:

- `localStorage.lm_mock_onboarding = '3'` simulates a user who finished onboarding step 3 (remove the key to undo).
- `localStorage.lm_mock_session = '1'` makes an active workout session exist.

## Layout

- `src/lib/components/ui`: UI kit (Card, StatTile, SegmentedControl, BottomSheet, ListRow, Toggle, Radio, Stepper, PhotoCapture, JobProgress, ...).
- `src/lib/components/charts`: TrendChart, BarChart, HabitGrid, MacroBar, Ring, Sparkline (custom SVG, d3-scale/d3-shape).
- `src/lib/components/vision/VisionOverlay.svelte`: interactive annotation overlay (normalized 0..1 coordinates on the analysis image).
- `src/lib/i18n/{en,id}/<area>.ts`: dictionaries per area; the Indonesian file is typed against the English one, so a missing key fails `npm run check`.
- `src/lib/api`: fetch client (`api`, `postSSE`, `waitForJob`), `Resource` and `JobRunner` helpers, types from `docs/API.md`.
