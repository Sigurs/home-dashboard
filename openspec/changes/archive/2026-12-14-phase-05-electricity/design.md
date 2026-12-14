# Design

## Context

Phase 2 already loads and validates the `electricity` config (url,
vat_percent, margin_c_per_kwh, cheap_below, expensive_above, windows) and the
schema has `electricity_prices(starts_at timestamptz pk,
price_eur_mwh_novat numeric)`. Background jobs follow the
`store.StartRetention` / `checks.Start` pattern: a goroutine sharing the
server's signal-derived context. The index page lives in `internal/links`
(phase 3) and renders `pageData` with `html/template`; §4 puts "SVG charts"
in `internal/web`. Everything must run stdlib-only in the pinned container
toolchain, and no committed file may contain times of day or timestamps
(§0) — DST fixtures are generated from code at runtime.

## Goals / Non-Goals

**Goals:**
- Fetch and cache spot prices every 30 minutes, idempotently, surviving
  fetch failures.
- Render the §6 electricity panel on the index: current price with label,
  today's stats, today+tomorrow SVG chart, cheapest windows, stale marking.
- Correct behaviour on daylight-saving days (92 and 100 slots).

**Non-Goals:**
- No phase-7 charts (WAN area, latency sparkline) — only the reusable SVG
  scaffolding in `internal/web`.
- No new config keys; `config.example.yaml` stays the exact §9 example.
- No fragment endpoint for the panel yet (phase 7 adds `/fragment/<name>`).

## Decisions

- **Store no-VAT EUR/MWh, compute display price in Go.** §6: store
  `PriceNoTax` ×1000; the displayed c/kWh is computed as
  `price_eur_kwh × (1 + vat_percent/100) × 100 + margin_c_per_kwh`. The API's
  `PriceWithTax` is ignored. `DisplayCPerKWh` is a pure function; the two-
  and three-decimal formats (`%.2f` main, `%.3f` tooltip) are precomputed in
  the panel data so the template stays dumb (the `checks.PanelData` pattern).
- **`DateTime` parsed as an instant.** `time.Parse(time.RFC3339, …)` accepts
  the `+02:00`/`+03:00` offsets the API sends and yields the correct instant
  regardless of the notation; nothing is interpreted as wall-clock in a
  fixed zone. Display converts with `time.LoadLocation(cfg.Timezone)`;
  `_ "time/tzdata"` is imported by `internal/electricity` so the zone is
  embedded in the binary (distroless has no system zoneinfo) and available
  to the tests too.
- **Fetcher shape.** `FetchOne(ctx, pool, cfg)` does one cycle (GET with
  `User-Agent: home-dashboard`, 1 MiB body cap, parse, upsert) and is the
  testable unit; `Start(ctx, pool, cfg)` is the 30-minute goroutine loop
  (fetch immediately, then on each tick, until ctx is cancelled) with one log
  line per cycle. Items with an unparseable `DateTime` are skipped; an empty
  or fully unusable response is an error. A failed fetch only logs (Warn) —
  cached data stays (§6).
- **Upsert.** One multi-row `INSERT … ON CONFLICT (starts_at) DO UPDATE SET
  price_eur_mwh_novat = EXCLUDED.price_eur_mwh_novat` — fetching twice is
  harmless. The 1 MiB body cap bounds the row count well under Postgres'
  parameter limit.
- **One query per panel render.** `store.PricesBetween(ctx, pool, start,
  end)` returns the slots in `[today 00:00, today+2d 00:00)` in the display
  timezone — that range covers the chart (today+tomorrow), today's stats and
  the next-24 h cheapest windows in one round trip. `PanelData` slices it in
  Go.
- **Classification boundaries are inclusive** (`≤ cheap_below` → cheap,
  `≥ expensive_above` → expensive, `< 0` → negative checked first). §6 does
  not say which side the thresholds fall on; the task's "at/below" and
  "at/above" wording settles it. Labels: "cheap", "normal", "expensive",
  "negative"; the label is always rendered next to the colour (§6).
- **Stale interpretation (recorded in NOTES.md):** stale ⟺ the latest stored
  slot's end (start + 15 min) is at or before `now + 2 h` — coverage is
  about to run out or has run out. A successful fetch always extends
  coverage into tomorrow, so a healthy fetcher is never stale. No rows at
  all renders "no data" (not "stale"). Pure function `IsStale(latestEndsAt,
  now)`; the 2 h window is a constant.
- **Cheapest windows:** for each configured duration (kept as its config
  string for display), n = duration/15 min; consider the stored slots with
  `starts_at` in `[now, now+24h)`; a candidate run must be contiguous in
  absolute time (first→last slot span exactly `(n−1)×15 min`, which for
  sorted unique slots implies every intermediate slot exists); lowest average
  displayed price wins, earliest on ties. **Short-data choice (recorded in
  NOTES.md):** a duration with no full contiguous run in the horizon renders
  "—" — the panel never invents a partial window. Durations shorter than one
  slot are rejected the same way (config validation already rejects bad
  durations).
- **Current price** is the slot that contains now (`starts_at ≤ now <
  starts_at + 15 min`); when no slot covers now (a data gap) the panel shows
  "—" — honest, and the stale indicator explains it.
- **Chart layout is index-based.** Bars sit at equal widths, one per slot in
  order; because slots are exactly 15 minutes apart in absolute time, index
  layout and time layout agree — including on DST days, where the fall-back
  hour repeats a wall-clock time but not an instant. The now marker and the
  midnight line are positioned by absolute time over the chart's span. Bars
  are coloured by classification via CSS classes (`fill: var(--…)` in
  app.css — SVG `fill` attributes cannot use `var()`); negative bars grow
  below a zero baseline. Geometry is built from formatted floats only (no
  user text), so marking the result `template.HTML` is safe; the comment in
  the code says so.
- **SVG helper location:** `internal/web/svg.go`, a single `SVGDoc(width,
  height, body)` function wrapping caller-built geometry in a responsive
  `<svg viewBox>` element — the part phase 7's area chart and sparkline will
  reuse. The electricity bar chart itself stays in `internal/electricity`
  (its colours and markers are price-specific); building phase-7 charts now
  would be speculative.
- **`links.Register` takes `*config.Config`** instead of just `[]config.Check`
  — the index needs the electricity settings and the display timezone too,
  and phase 6 will need the MikroTik config; passing the whole config avoids
  another signature change. The links tests build a small `*config.Config`.
- **Compose electricity URL:** `http://mockapi:8081/TodayAndDayForward`, the
  phase-6 mockapi target (§10). Until phase 6 the service does not exist, so
  the fetch fails harmlessly (DNS error logged every 30 min) and the panel
  shows "no data" — `./build.sh up` stays healthy. Pointing at the real
  api.spot-hinta.fi is not allowed for local testing (§2).
- **DST fixtures generated from code** (§0/§6): a test helper starts at
  local midnight in Europe/Helsinki and advances 15 minutes (absolute time)
  until the next local midnight, so the slot count (96 / 92 / 100) falls out
  of the calendar; the spring-forward date (last Sunday of March) and
  fall-back date (last Sunday of October) appear only as dates, which §0
  allows.

## Risks / Trade-offs

- A unreachable price API logs a Warn every 30 minutes; acceptable for a
  home dashboard and it is exactly §6's "log it, keep cached data".
- `electricity_prices` grows ~96 rows/day plus tomorrow's forward prices;
  the phase-2 retention job prunes it after 90 days (§2).
- The chart has no axis labels (bars + now/midnight lines only); the numeric
  context lives in the adjacent HTML text. Keeps the SVG free of strings —
  and therefore free of escaping concerns.
- Index-based chart layout ignores wall-clock repeats on fall-back days (two
  bars share a local hour); instants stay distinct and correctly ordered,
  which is what the data actually is.