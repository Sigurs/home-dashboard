# Tasks: phase-07-charts

## 1. Store queries (internal/store)

- [x] 1.1 `internal/store/mikrotik.go`: `WanSamplesSince(ctx, pool, since)` — `wan_samples` rows with `sampled_at >= $1`, ordered by `sampled_at`; returns a `WanSample{At, RxBps, TxBps}` slice.
- [x] 1.2 `internal/store/checks.go`: `RecentCheckLatencies(ctx, pool, since, limit)` — newest `limit` latencies per check within the window via a `row_number() OVER (PARTITION BY check_name …)` subquery, returned as `map[string][]int` re-ordered oldest-first in Go.
- [x] 1.3 DB tests (requireDB/skip-without-DATABASE_URL pattern): window boundaries + ordering for both queries; the per-check cap keeps the newest N, oldest-first; checks without rows are absent.

## 2. WAN area chart (internal/mikrotik)

- [x] 2.1 `internal/mikrotik/chart.go`: pure `wanChartSVG(samples []store.WanSample, now time.Time) template.HTML` on `web.SVGDoc` (720×140): time-based x over `[now−24 h, now]`, two closed area paths (`area-rx`, `area-tx` classes), scale floored at 1 Mbit/s + 10 % head-room, numbers-only geometry; <2 samples → empty `SVGDoc`.
- [x] 2.2 `Internet` panel gains `Chart template.HTML` (set only when the chart drew); `PanelData` runs `WanSamplesSince(now−24 h)` and calls the builder.
- [x] 2.3 Pure builder tests: well-formed XML; rx/tx area elements present with the right classes; empty and single-sample inputs produce no area paths; coordinates are finite numbers (no NaN/Inf in the output).
- [x] 2.4 `web/templates/index.html` internet section: render `{{.Mikrotik.Internet.Chart}}` in the reserved slot, else the empty-state message ("Not enough samples yet.").

## 3. Latency sparklines (internal/checks)

- [x] 3.1 `internal/checks/sparkline.go`: pure `SparklineSVG(latencies []int) template.HTML` — viewBox 64×18, one `<polyline class="spark">`, scaled to max (floor 1 ms), 1 px margins, oldest→newest; fewer than two points → `""`. Constants `sparkPoints = 24` and the 24 h window (recorded).
- [x] 3.2 `CheckStatus` gains `Sparkline template.HTML`; `PanelData` runs `RecentCheckLatencies` and `panelFrom` fills it; `UnknownPanel` leaves it empty.
- [x] 3.3 Pure builder tests: well-formed XML with the right point count; empty input → empty string; flat/zero latencies stay finite.
- [x] 3.4 Panel test: a check with fixture rows gets a sparkline, a check without rows does not (the "—" row is unchanged).
- [x] 3.5 `web/templates/index.html` checks row: render the sparkline in the reserved slot (remove the phase-4 comment).

## 4. Summary tiles (internal/links)

- [x] 4.1 `internal/links/tiles.go`: `Tiles` struct + pure `buildTiles(checkGroups, elecPanel, mkPanel)` — price+label, ↓/↑ Mbit/s, up/total (+ first down name), wifi count + new-device count; per-source degradation to "—" + hint; no new queries.
- [x] 4.2 `pageData` gains `Tiles`; the index handler (and thus every fragment) carries it.
- [x] 4.3 Unit tests for `buildTiles`: full data; nil electricity; nil/unreachable mikrotik; a down check (name appended); fresh start (unknown ≠ down).
- [x] 4.4 `web/templates/index.html`: the tiles `<section class="tiles" data-refresh="10" data-fragment="tiles">` row above the panels + `web/static/app.css` tile styles (theme variables only, TestTheme green).

## 5. Fragment refresh (templates, links, app.js, css)

- [x] 5.1 Restructure `web/templates/index.html`: each live section's inner content moves into `web/templates/<name>.html` as `{{define "<name>"}}`; the shell includes them with `{{template "<name>" .}}`. Fragment set: `tiles`, `checks`, `electricity`, `internet`, `wifi`, `health`, `devices` (recorded).
- [x] 5.2 `internal/links`: `GET /fragment/{name}` — fixed whitelist map (unknown → 404), renders the named template with the same `pageData`; read-only GET, no CrossOriginProtection needed. Existing per-section `data-refresh`/`data-fragment` attributes on the shell's `<section>` elements (intervals per the design table).
- [x] 5.3 app.js refresh routine: recursive `setTimeout` per `[data-refresh]` element (recorded — no pile-up), `fetch("/fragment/" + data-fragment)`, `innerHTML` swap on ok, old content kept on error; compact `syncEditClass`, `saveBookmarks` and `postOrder` to stay ≤ 150 lines (recorded trims); `TestAppJSSizeBudget` green.
- [x] 5.4 app.css: `.area-rx`/`.area-tx` fills (+opacity) and `.spark` stroke from theme variables.
- [x] 5.5 Fragment tests (DB-backed, requireDB pattern): every fragment name → 200 with its content (electricity contains "c/kWh" with stored prices; the tiles fragment contains its unit); unknown name → 404; the index contains `data-refresh`/`data-fragment` attributes; no regression in the existing index tests.

## 6. Docs

- [x] 6.1 `NOTES.md`: Status entry + Decisions (fragment name set, refresh intervals, sparkline window, WAN chart scale/floor + time-based x, tile data sources and degradation rules, app.js trims and line count, refresh-keeps-running-when-hidden choice).

## 7. Phase check (PLAN.md §11 row 7) — acceptance criteria

- [x] 7.1 `./build.sh lint` green.
- [x] 7.2 `./build.sh test` green: both chart builders well-formed + empty-data handling, store query tests, tiles unit tests, fragment endpoint tests (200s + "c/kWh" + 404), data-refresh rendering, app.js budget, no regressions.
- [x] 7.3 `./build.sh image` green (both images under 30 MB).
- [x] 7.4 `./build.sh up` → `/` 200 with the tiles row rendered, the WAN chart (or its empty state — record what the poll cycle produced), sparklines for checks with results, every `/fragment/<name>` 200 via curl, the electricity fragment containing "c/kWh", `/healthz` 200 → `down` clean.
- [x] 7.5 Refresh loop demonstrated: a fragment fetched twice around a poll cycle whose data moves (record the observation).