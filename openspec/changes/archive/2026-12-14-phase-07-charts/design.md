# Design: phase-07-charts

## Context

PLAN.md §11 row 7. The data exists (`wan_samples` minute rows from the
phase-6 poller, `check_results` rows from the phase-4 scheduler); the page
has reserved slots for both charts (§6) and a tiles row + fragment-refresh
model (§7) that do not exist yet. `internal/web/svg.go` provides the
`SVGDoc(width, height, body) template.HTML` helper: numbers-only geometry,
result trusted by html/template — caller-built bodies must never contain
user text. The electricity bar chart (`internal/electricity/panel.go`) is
the precedent for colours-via-CSS-classes, empty-data handling and the
`PanelData` display-string pattern.

## Goals / Non-Goals

**Goals:** WAN 24 h area chart, per-check latency sparklines, summary tiles
row, `/fragment/<name>` endpoints + `data-refresh` client swap, tests per
§11 row 7, no regressions.

**Non-Goals:** no new config keys, no new dependencies, no WebSocket/SSE
push (the §7 model is polling), no chart interactivity (tooltips on the
charts), no changes to the links/checks/electricity/mikrotik behaviour
beyond the new fields.

## Decisions

### Fragment set, routing and rendering

- **Fragment names (recorded):** `tiles`, `checks`, `electricity`,
  `internet`, `wifi`, `health`, `devices` — the seven live sections. The
  top bar, bookmarks grid and export/import are NOT fragments (they carry
  user editing state; refreshing them would fight the user).
- **Route lives in `internal/links`** (recorded): `links` owns the index
  handler, the `pageData` composition and the template set; the fragments
  are index partials, so `GET /fragment/{name}` is registered next to them
  in `Register`. It is a plain read-only GET — no `CrossOriginProtection`
  (safe method, same-origin fetches only).
- **Template structure:** `web/templates/index.html` keeps the page shell
  and includes each live section via `{{template "<name>" .}}`; each section
  becomes `web/templates/<name>.html` containing
  `{{define "<name>"}}…{{end}}` — the section's INNER content (no wrapping
  `<section>`), so the same partial renders inline inside the page's
  `<section data-refresh data-fragment>` element and standalone at the
  fragment URL. All files are parsed into one template set
  (`ParseFS(web.FS, "templates/*.html")`); the fragment handler executes
  the named template with the same `pageData`.
- **Unknown names → 404:** the handler checks the name against a fixed
  map of the seven names before executing — no arbitrary template lookup.
- **A fragment rebuilds `pageData`** (the panel queries run per request).
  That is the §7 model ("rendered on the server and also served as a
  fragment"); at home-LAN request rates the queries are cheap, and it keeps
  one code path for inline and fragment rendering.

### Refresh intervals (recorded)

`data-refresh="N"` per element, chosen per data velocity:

| fragment | N | why |
|---|---|---|
| tiles | 10 | §7 diagram fixes the tiles at 10 s |
| internet | 10 | live rates; the compose poll interval is 5 s |
| checks | 30 | the default check interval is 30 s |
| wifi | 30 | client list follows the poll cycle |
| electricity | 60 | prices change per 15-min slot, fetched every 30 min |
| health | 60 | slow-moving |
| devices | 60 | slow-moving |

### app.js refresh routine

- **Recursive `setTimeout` per element, not `setInterval`** (recorded):
  the next fetch is scheduled only after the previous one settled, so a
  slow response can never pile up overlapping fetches. `setInterval` would
  fire regardless of an in-flight request.
- **Refresh keeps running when the page is hidden** (recorded): the task
  says keep it simple; a hidden tab's timers are throttled by the browser
  anyway, and pausing would add a `visibilitychange` listener for no
  visible benefit on a dashboard that is usually left open.
- **CSP safety:** the fetch URL is the constant `"/fragment/"` plus the
  `data-fragment` attribute value — a literal our own template renders from
  the fixed name set, never user input; the response is same-origin HTML
  swapped via `innerHTML`, which the CSP does not evaluate as script
  (`script-src 'self'` governs executed code, not inserted markup). Failed
  fetches keep the old content until the next cycle.
- **Line budget:** the routine adds ~13 lines; `TestAppJSSizeBudget` caps
  the file at 150 newlines (currently 139). To stay under, three existing
  sections are compacted without behaviour change (recorded in NOTES.md):
  the edit-mode `syncEditClass` wrapper becomes one arrow function,
  `saveBookmarks`' body becomes one line, and `postOrder`'s fetch-init
  object becomes one variable. The search and icon sections are untouched.

### WAN area chart

- **Builder lives in `internal/mikrotik`** (`chart.go`): the Internet panel
  owns the data (same rule as the electricity chart living in
  `internal/electricity`). Pure function over `[]store.WanSample` returning
  `template.HTML`; empty or <2 samples → the empty `SVGDoc` (phase-5
  precedent) and `PanelData` leaves `Internet.Chart` unset so the template
  renders the empty-state message.
- **Geometry:** viewBox 720×140 (same as the electricity chart). X is
  TIME-based over `[now−24 h, now]` (samples are minute buckets with gaps
  when the router was down — unlike the electricity chart's slot indices,
  time layout is the honest one). Each series is one closed area path:
  along the points, then down to the baseline, back to the first x, closed
  (`M x0,y0 L … L xn,yn L xn,H L x0,H Z`). All coordinates are formatted
  floats — no user text ever reaches the SVG (SVGDoc contract).
- **Scale:** `hi = max(rx, tx)` over the window; floored at 1 Mbit/s so a
  quiet line is not amplified to full height by noise (recorded floor),
  plus 10 % head-room; `lo = 0` (rates are never negative).
- **Colours:** CSS classes `.area-rx { fill: var(--cyan) }` /
  `.area-tx { fill: var(--magenta) }` with `fill-opacity` so the overlap of
  the two areas stays readable (§8: rx cyan, tx magenta). SVG `fill`
  attributes cannot use `var()`, hence classes (the electricity-bar
  precedent); no colour literals outside `:root` (TestTheme green).
- **Query:** `store.WanSamplesSince(ctx, pool, now.Add(-24h))` — one
  query, ordered by `sampled_at`; `PanelData` passes the slice to the
  builder. Degrade: a query failure follows the existing mikrotik-panel
  path (logged, "Router data unavailable."); the chart never fails the page
  on its own.

### Latency sparklines

- **Window (recorded):** the last **24 results within 24 h** per check —
  ≈ the last hour at the default 30 s interval, but bounded by recency, so
  a check that only runs hourly still shows its last day. Both numbers are
  constants in `internal/checks` (`sparkPoints = 24`, window 24 h).
- **Which latencies:** every recent row's `latency_ms` regardless of ok —
  a down run's latency is the time until the failure, which is exactly what
  a sparkline should show around an outage.
- **Query:** `store.RecentCheckLatencies` — one query with a
  `row_number() OVER (PARTITION BY check_name ORDER BY checked_at DESC)`
  subquery capped at 24, re-ordered oldest-first per check in Go
  (`map[string][]int`).
- **Builder lives in `internal/checks`** (`sparkline.go`): pure function
  `SparklineSVG(latencies []int) template.HTML` — viewBox 64×18, one
  `<polyline class="spark">` scaled to the max latency (floor 1 ms so a
  zero-latency run still draws a visible line at the baseline), 1 px
  margins, points oldest→newest. Fewer than two points cannot draw a line,
  so the builder returns `""` (the row keeps its "—" metrics and renders no
  sparkline element, §6). Stroke colour via
  `.spark { stroke: var(--blue) }` (recorded choice; §8 fixes no sparkline
  colour).
- **Plumbing:** `checks.PanelData` runs the extra query and `panelFrom`
  fills `CheckStatus.Sparkline`; `UnknownPanel` leaves it empty. The
  template renders `{{if .Sparkline}}{{.Sparkline}}{{end}}` in the reserved
  slot.

### Summary tiles

- **Built in `internal/links/tiles.go`** from the ALREADY-computed panel
  data (`pageData`): `buildTiles(checkGroups, elecPanel, mkPanel) Tiles` —
  no new queries, no re-query of the router (task constraint). Pure
  function, unit-tested.
- **Tile contents (recorded, simple per the task):**
  - ⚡ price: `Current.Text` + class + label; "—" when the electricity panel
    is nil / has no data / has no current slot ("no prices" hint).
  - ↓/↑ WAN: rx/tx Mbit/s strings; "—" when the mikrotik panel is nil
    ("unavailable" hint), no rate yet ("waiting" hint) or the router is
    unreachable ("unreachable" hint).
  - ● checks: `up/total` where total counts all configured checks and up =
    total − down (unknown counts as not-up is wrong for a fresh start; the
    recorded rule is up = total − down, matching §7's "11/12 up" + "nas-ssh
    down"); the first down check's name is appended when any is down.
  - 📶 wifi: client count + new-devices count; "—" with the same hints as
    the WAN tile.
- **Rendering:** a `<section class="tiles" data-refresh="10"
  data-fragment="tiles">` row above the panels; four `.tile` boxes, value +
  hint lines, theme variables only.

### Security

- Fragment endpoints: read-only GETs, same origin, fixed name whitelist, no
  user input in the SQL or the templates beyond the existing escaped
  pageData. No new mutating routes; `CrossOriginProtection` unchanged.
- Chart geometry stays numbers-only per the SVGDoc contract: every value in
  the SVG bodies is a formatted number computed in Go; no check names, MACs
  or other user text reaches any chart builder.
- app.js fetches only `"/fragment/" + <server-rendered literal>`; nothing
  from the response is evaluated as script (innerHTML of trusted
  server-rendered HTML — the same content the page already ships).

## Risks / Trade-offs

- **Fragment polling multiplies DB load** (7 fragments × their intervals).
  Accepted for a home LAN: each fragment is one or two indexed queries; the
  intervals above keep it to a few queries per second at most.
- **innerHTML swap discards transient state** inside a fragment (e.g. an
  open `<details>` in new devices, a focused Acknowledge button). Accepted:
  the live sections are read-mostly; bookmarks/edit state deliberately lives
  outside the fragment set.
- **One sample renders no chart** (an area needs ≥2 points). The empty-state
  message says so; after the first full minute of polling the chart appears.