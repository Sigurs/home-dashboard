# Proposal

## Why

Phase 7 of PLAN.md §11 row 7: "24h charts (WAN, latency sparklines), summary
tiles, fragment refresh". The data behind the charts already exists — the
phase-6 poller writes one `wan_samples` row per minute and the phase-4
scheduler writes one `check_results` row per run — but the page shows only
point-in-time numbers: the Internet panel's 24 h chart slot and the checks
row's sparkline slot are still template comments (§6/§7 reserve them), there
is no at-a-glance summary row (§7's tiles diagram), and every panel update
still needs a full page reload (§7's live-refresh model). This phase fills
all three.

## What Changes

- **WAN 24 h area chart** in the Internet panel (§6: "Mbit/s, plus a 24 h SVG
  area chart of rx and tx"): two areas (rx cyan, tx magenta, §8) on one chart,
  built on the phase-5 `web.SVGDoc` helper with numbers-only geometry. New
  store query `WanSamplesSince` (one query over the last 24 h, sliced in Go).
  Scaled to the window max with a sane floor; fewer than two samples renders
  an empty-state message instead of a chart (the phase-5 bar chart is the
  precedent). Fills the reserved chart slot in the Internet panel.
- **Latency sparklines** per check row (§6: "the last latency, uptime % over
  24 h, and a latency sparkline"): a small SVG polyline of the check's recent
  latencies from `check_results` — the last 24 results within 24 h per check
  (recorded window choice), one extra store query, sliced in Go. No results →
  the existing "—" and no sparkline. Fills the reserved slot in the checks row.
- **Summary tiles** (§7 diagram, refresh 10 s): a tiles row above the panels —
  ⚡ current price + class label, ↓/↑ WAN Mbit/s, ● checks up/total (+ the
  first down check's name when one is down), 📶 wifi client count + new-device
  count. Built server-side from the SAME panel data the page already renders
  (no re-query of the router); each tile degrades individually ("—" + hint).
- **Fragment refresh** (§7): `web/templates/index.html` is restructured into
  named partials; each live section renders inline AND at
  `GET /fragment/<name>` (route registered in `internal/links`, which owns the
  index). Fragment set (recorded): `tiles`, `checks`, `electricity`,
  `internet`, `wifi`, `health`, `devices`. Elements carry
  `data-refresh="N" data-fragment="<name>"`; a small app.js routine swaps
  `innerHTML` with a fresh fetch every N seconds (recursive setTimeout per
  element — recorded — so responses never pile up). Same-origin GETs of
  server-rendered HTML: CSP-safe, read-only, no new mutating routes. Without
  JS everything still renders server-side (fragments are progressive
  enhancement only).
- **app.js** stays within its ~150-line budget (`TestAppJSSizeBudget`): the
  refresh routine is added and the edit-mode / saveBookmarks / postOrder
  sections are compacted without behaviour change (recorded in NOTES.md).
- **CSS**: tile row, WAN area classes and sparkline stroke, using only theme
  variables (`TestTheme` stays green).
- No new Go dependencies (§3): `math`, `strings`, `fmt` only; `go.mod`
  unchanged.

## Capabilities

### Modified Capabilities

- `dashboard-server`: the index page gains the summary tiles row, the WAN
  area chart, per-check latency sparklines and the `data-refresh` wiring;
  every live section is also served as a fragment at `/fragment/<name>`
  (200 + the section's HTML; the electricity fragment contains "c/kWh" per
  §10 smoke check 2); unknown fragment names 404. The page keeps working
  without JavaScript.
- `status-checks`: the status checks panel now renders the latency sparkline
  (the phase-4 reservation is fulfilled); checks without results render no
  sparkline.
- `mikrotik`: the Internet panel now renders the 24 h WAN area chart (the
  phase-6 reservation is fulfilled); with fewer than two `wan_samples` rows
  in the window it renders an empty state.
- `data-store`: new read queries — `wan_samples` rows since a time and the
  recent per-check latencies for the sparklines.

## Impact

- New files: `web/templates/` partials for the seven live sections;
  `internal/mikrotik/chart.go` + tests; `internal/checks/sparkline.go` +
  tests; `internal/links/tiles.go` + tests; fragment tests in
  `internal/links`; store query tests.
- Changed files: `web/templates/index.html` (restructured into partial
  includes), `internal/links/links.go` (+`links_test.go`) (fragment route,
  tiles in pageData), `internal/checks/panel.go` (sparkline data),
  `internal/mikrotik/panel.go` (chart data), `internal/store/` (two queries),
  `web/static/app.js` (refresh routine + compaction), `web/static/app.css`
  (tiles, areas, sparkline), `NOTES.md`.
- No behaviour removed: `/healthz`, links CRUD, checks, electricity,
  retention and the four router panels stay as they are; the reserved-slot
  comments are replaced by the real content.