# Tasks: phase-05-electricity

## 1. Store queries (internal/store)

- [x] 1.1 `internal/store/electricity.go`: `Price` type (starts_at, price_eur_mwh_novat), `UpsertPrices` (one multi-row `INSERT … ON CONFLICT (starts_at) DO UPDATE`, empty slice is a no-op) and `PricesBetween` (slots in `[start, end)`, ordered), plain functions over `*pgxpool.Pool`.

## 2. SVG scaffolding (internal/web)

- [x] 2.1 `internal/web/svg.go`: `SVGDoc(width, height, body)` wraps caller-built geometry in a well-formed responsive `<svg viewBox>` element (reusable by phase 7's charts; body must be numbers-only markup — documented). Test: well-formed XML, empty content handled.

## 3. Price logic (internal/electricity)

- [x] 3.1 `internal/electricity/electricity.go`: `Classify` (negative → cyan checked first; ≤ cheap_below → cheap; ≥ expensive_above → expensive; else normal) with text labels cheap/normal/expensive/negative; `DisplayCPerKWh` (EUR/MWh → EUR/kWh → ×(1+VAT/100) → ×100 → + margin); two-decimal main and three-decimal tooltip formatting; `IsStale` (latest slot end within 2 h of now); `_ "time/tzdata"` import so the configured zone works in the distroless image.
- [x] 3.2 Cheapest windows: pure search over stored slots — for each configured duration, the contiguous run of n = duration/15 min slots within `[now, now+24h)` with the lowest average displayed price; no full run → not found ("—").
- [x] 3.3 `parseResponse`: the verified §6 JSON array shape; `DateTime` parsed as an instant (RFC3339 with offset); `PriceNoTax` ×1000 → EUR/MWh no VAT; unparseable items skipped; empty/unusable response is an error.

## 4. Fetcher (internal/electricity)

- [x] 4.1 `FetchOne(ctx, pool, cfg)`: GET the configured url with `User-Agent: home-dashboard`, 1 MiB body cap, parse, upsert; returns the slot count; any failure returns an error and leaves stored data untouched.
- [x] 4.2 `Start(ctx, pool, cfg)`: goroutine on the shared context — fetch on startup, then every 30 minutes, until cancelled (retention-job pattern); one log line per cycle (ok, item count, error); a failed fetch logs and keeps cached data.
- [x] 4.3 `cmd/dashboard/main.go`: start the fetcher next to `checks.Start`; pass `cfg` to `links.Register` (signature change: `*config.Config` instead of `[]config.Check`).

## 5. Panel and page

- [x] 5.1 `electricity.PanelData(ctx, pool, cfg)`: one `PricesBetween` query over `[today 00:00, today+2d 00:00)` in the display timezone; current price (slot containing now, "—" without one), today's avg/min/max ("—" without today's slots), stale flag, cheapest windows, precomputed display strings.
- [x] 5.2 Chart: `chartSVG` builds the today+tomorrow bar chart via `web.SVGDoc` — one bar per slot coloured by classification class, negative bars below a zero baseline, now marker, midnight line; empty slots → well-formed empty SVG.
- [x] 5.3 `internal/links`: `pageData` gains `Electricity *electricity.Panel`; the index handler calls `PanelData` and degrades to nil (logged) on error; placeholder text drops "Electricity".
- [x] 5.4 `web/templates/index.html`: server-rendered electricity section (current price big + coloured + label + stale indicator, today's stats, chart, cheapest windows; "no data" / degradation branches).
- [x] 5.5 `web/static/app.css`: electricity panel, price class colours and bar `fill` classes using only theme variables.
- [x] 5.6 `config.compose.yaml`: `electricity.url` points at the future mockapi (`http://mockapi:8081/TodayAndDayForward`); the fetch fails harmlessly until phase 6; `config.example.yaml` unchanged (exact §9 example).

## 6. Acceptance criteria (PLAN.md §11 phase 5 check + §6 "Tests")

- [x] 6.1 Parsing the fixture: the verified §6 JSON shape (generated at runtime, winter + summer offsets) parses to the right instants and EUR/MWh values; empty/garbage bodies error.
- [x] 6.2 VAT and margin maths: 54.27 EUR/MWh + 25.5 % VAT → 6.81 c/kWh displayed (6.811 tooltip); + 2 c margin → 8.81; two vs three decimals.
- [x] 6.3 Classification boundaries: at/below cheap_below, at/above expensive_above, in between, negative; every class carries a non-empty text label.
- [x] 6.4 Cheapest window: correct start/end/average for 1h and 3h over a known fixture; the graceful short-data case renders "—".
- [x] 6.5 Daylight-saving days: fixtures GENERATED from code (advance 15 minutes in Europe/Helsinki across the boundary date) — 92 slots on the spring-forward day, 100 on the fall-back day; chart and window logic handle both without panicking or mis-aligning.
- [x] 6.6 Fetcher upsert is idempotent: fetching the same fixture twice (httptest server for the url) leaves one row per slot (real DB, skip without `DATABASE_URL`).
- [x] 6.7 Stale logic per the recorded interpretation: ends within 2 h → stale, beyond → fresh; no data → "no data".
- [x] 6.8 SVG chart is well-formed (XML-parsable) and handles empty/no-data gracefully.
- [x] 6.9 `./build.sh lint` passes.
- [x] 6.10 `./build.sh test` passes.
- [x] 6.11 `./build.sh image` passes (image still under 30 MB).
- [x] 6.12 `./build.sh up`, `curl localhost:8080/` returns 200 with the electricity panel present (even as "no data"), then `./build.sh down`.
- [x] 6.13 `NOTES.md` updated: stale interpretation, classification labels, cheapest-window short-data choice, SVG helper location, compose url choice, `Register` signature change.