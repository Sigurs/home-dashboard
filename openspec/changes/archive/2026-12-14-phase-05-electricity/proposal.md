# Proposal

## Why

Phase 5 of PLAN.md §11 row 5: "Electricity: fetcher, store, panel and chart".
The config layer (phase 2) already loads and validates the `electricity`
settings, and the schema (phase 2) already has `electricity_prices`, but
nothing fetches spot prices or shows them. This is the panel that answers
"is electricity cheap right now — when should I run the dishwasher?".

## What Changes

- New `internal/electricity` package: fetch, store (upsert), classify,
  cheapest-window (§6 "Electricity (Finland)").
- Fetcher (`electricity.Start`, wired into `main.go` next to `checks.Start`):
  GET the configured `electricity.url` with `User-Agent: home-dashboard`;
  fetch on startup, then every 30 minutes, in a goroutine on the shared
  context. The response is a JSON array of spot-hinta.fi items
  (verified 2026-12-13, §6): `PriceNoTax` (EUR/kWh, 15-minute slots) is
  converted to EUR/MWh (×1000) and upserted into `electricity_prices` keyed
  by `starts_at` with `ON CONFLICT DO UPDATE`, so fetching twice is harmless.
  `DateTime` strings carry UTC offsets and are parsed as instants. On a failed
  fetch: log it, keep the cached data, do not crash, do not clear. One log
  line per fetch cycle (ok, item count, error).
- Timezone: slots are stored as timestamptz (UTC) and displayed in the
  configured `timezone` (default Europe/Helsinki) via stdlib `time` with
  `_ "time/tzdata"` so the zone works in the distroless image.
- Displayed price computed by the dashboard, not taken from the API:
  `displayed_c_per_kwh = price_eur_kwh × (1 + vat_percent/100) × 100 +
  margin_c_per_kwh`; two decimals in the main display, three in tooltips.
- Classification on the price AS DISPLAYED: negative → cyan; at/below
  `cheap_below` → green; at/above `expensive_above` → red; in between →
  yellow. A text label ("cheap"/"normal"/"expensive"/"negative") always
  accompanies the colour for colour-blind readers (§6).
- Stale handling: the panel is marked stale when the latest stored slot's end
  is within 2 hours of now (coverage about to run out or already out); a
  successful fetch extends coverage into tomorrow, so a healthy fetcher is
  never stale. The interpretation is recorded in NOTES.md.
- Panel data: `electricity.PanelData(ctx, pool, cfg)` (mirrors
  `checks.PanelData`) rendered server-side on the index by the existing
  `internal/links` handler: current price big and coloured with its label,
  today's average/min/max in the display timezone, an SVG bar chart of today
  and tomorrow (one bar per 15-minute slot, now marker, midnight line), and
  the cheapest window within the next 24 h for each configured duration
  (default `[1h, 3h]`) with start, end and average.
- SVG chart scaffolding goes in `internal/web` (§4) as a small helper
  reusable by phase 7's WAN area chart and latency sparkline; phase-7 charts
  are NOT built now.
- `links.Register` takes the whole `*config.Config` (the index needs the
  electricity settings and timezone, not just the check list).
- The index "panels arrive in later phases" placeholder drops "Electricity".
- `config.compose.yaml` points `electricity.url` at the future mockapi
  (`http://mockapi:8081/TodayAndDayForward`); until phase 6 adds that service
  the fetch fails harmlessly and the panel shows "no data" — a failed fetch
  never breaks the page. `config.example.yaml` keeps the exact §9 example.
- No new Go dependencies (§3): `encoding/json`, `net/http`, `time`,
  `time/tzdata`, `math`, `fmt`, `strings`, `log/slog` only; `go.mod`
  unchanged.

## Capabilities

### New Capabilities

- `electricity`: the spot-price fetcher and its 30-minute schedule, the
  `electricity_prices` upsert, the displayed-price maths (VAT + margin), the
  cheap/normal/expensive/negative classification with text labels, the
  cheapest-window search, the stale rule, and the server-rendered electricity
  panel (current price, today's stats, today+tomorrow SVG chart, cheapest
  windows) — including correct handling of daylight-saving days (92 and 100
  slots) with fixtures generated from code.

### Modified Capabilities

- `dashboard-server`: the index page now includes the server-rendered
  electricity panel (§7); the placeholder text no longer promises electricity
  in a later phase; the page keeps working (200, panel degrades to "no
  data") when a price fetch or query fails.

## Impact

- New files: `internal/electricity/` (fetch, panel data, chart, pure price
  logic, tests), `internal/store/electricity.go` (upsert + range query),
  `internal/web/svg.go` (chart scaffolding helper + test).
- Changed files: `cmd/dashboard/main.go` (start the fetcher, pass the config
  to the links handlers), `internal/links/links.go` + `links_test.go`
  (`Register` signature, electricity panel in `pageData`),
  `web/templates/index.html` (electricity section, placeholder text),
  `web/static/app.css` (price/chart styles from the theme variables),
  `config.compose.yaml` (electricity url), `NOTES.md`.
- No dependency changes; no behavior removed (`/healthz`, links, checks and
  retention stay as they are).