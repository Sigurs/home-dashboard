# electricity Specification

## Purpose
TBD - created by archiving change phase-05-electricity. Update Purpose after archive.

## Requirements

### Requirement: Spot price fetching

The server SHALL fetch spot prices by GETting the configured
`electricity.url` with the header `User-Agent: home-dashboard`, once on
startup and then every 30 minutes, in a goroutine on the server's shared
context that stops when the context is cancelled (the retention-job pattern).
Each fetch cycle SHALL log one line carrying ok, the item count and the
error, and a failed fetch SHALL keep the cached prices: log it, do not crash,
do not clear stored data.

#### Scenario: successful fetch

- **WHEN** the configured URL answers with the verified JSON array shape
- **THEN** one log line records ok with the item count
- **AND** the prices are stored

#### Scenario: failed fetch keeps cached data

- **WHEN** the URL is unreachable, answers non-200, or returns an empty,
  unusable or oversized body (the read is capped before parsing)
- **THEN** the failure is logged and stored prices are untouched

#### Scenario: fetcher stops on shutdown

- **WHEN** the shared context is cancelled
- **THEN** the fetch goroutine returns

### Requirement: Storing spot prices

The fetcher SHALL store `PriceNoTax` (EUR/kWh) converted to EUR/MWh (×1000),
without VAT, as one row per 15-minute slot in `electricity_prices`
(`starts_at`, `price_eur_mwh_novat`). Writes SHALL be an upsert keyed by
`starts_at` (`ON CONFLICT DO UPDATE`), so fetching the same fixture twice
leaves exactly one row per slot. `DateTime` strings carry UTC offsets and
SHALL be parsed as instants, never as wall-clock in a fixed zone.

#### Scenario: upsert is idempotent

- **WHEN** the same response is fetched twice
- **THEN** `electricity_prices` holds one row per slot with the latest price

#### Scenario: offsets are parsed as instants

- **WHEN** a `DateTime` carries a `+02:00` (winter) or `+03:00` (summer)
  offset
- **THEN** the stored instant equals the instant the offset describes, so
  the same moment yields the same `starts_at` whichever offset notation the
  API used

### Requirement: Displayed price maths

The dashboard SHALL compute the displayed price itself from the stored
no-VAT EUR/MWh value: `displayed_c_per_kwh = price_eur_kwh ×
(1 + vat_percent/100) × 100 + margin_c_per_kwh`. The API's `PriceWithTax`
SHALL NOT be stored or displayed. The main display SHALL show two decimals
and tooltips three.

#### Scenario: VAT and margin

- **WHEN** a slot stores 54.27 EUR/MWh no VAT with 25.5 % VAT and no margin
- **THEN** the displayed price is 6.81 c/kWh (6.811 in the tooltip)
- **WHEN** a margin of 2 c/kWh is configured
- **THEN** the displayed price is 8.81 c/kWh

### Requirement: Price classification

The panel SHALL classify the price AS DISPLAYED: negative prices cyan
("negative"); prices at or below `cheap_below` green ("cheap"); prices at or
above `expensive_above` red ("expensive"); in between yellow ("normal").
Every coloured price SHALL always carry its text label next to the colour,
for colour-blind readers. Boundaries are inclusive on the cheap and
expensive sides (recorded in NOTES.md).

#### Scenario: boundaries

- **WHEN** `cheap_below` is 5.0 and `expensive_above` is 15.0
- **THEN** 4.99 and 5.0 are cheap, 5.01 and 14.99 are normal, 15.0 and 15.01
  are expensive, and −0.01 is negative

#### Scenario: label accompanies colour

- **WHEN** any price is rendered
- **THEN** a text label ("cheap", "normal", "expensive" or "negative") is
  shown next to its colour

### Requirement: Cheapest windows

For each duration in `electricity.windows` (default `[1h, 3h]`) the panel
SHALL find, within the next 24 hours, the contiguous run of 15-minute slots
with the lowest average displayed price (1h = 4 slots, 3h = 12 slots) and
SHALL show its start, end and average price. A duration without a full
contiguous run inside the next 24 h renders "—" (recorded in NOTES.md).

#### Scenario: known price profile

- **WHEN** the stored slots contain a 1-hour dip and a separate 3-hour dip
- **THEN** the 1h window is the dip with the correct start, end and average
- **AND** the 3h window is the 3-hour dip with the correct start, end and
  average

#### Scenario: not enough data

- **WHEN** fewer slots than a duration's length remain in the next 24 h
- **THEN** that duration renders "—" and the page does not fail

### Requirement: Stale marking

The panel SHALL be marked stale when the latest stored slot's end (start +
15 minutes) is within 2 hours of now — coverage is about to run out or has
already run out (the interpretation recorded in NOTES.md). A stale panel
SHALL show a "stale" indicator while still showing the cached data. With no
stored prices at all the panel SHALL show "no data" instead.

#### Scenario: coverage running out

- **WHEN** the latest slot ends in 90 minutes
- **THEN** the panel is stale and the indicator is rendered

#### Scenario: healthy coverage

- **WHEN** the latest slot ends more than 2 hours in the future
- **THEN** the panel is not stale

### Requirement: Electricity panel

The index page SHALL render a server-side electricity section, titled
"Electricity cost" in its heading and accessible name, built by
`electricity.PanelData(ctx, pool, cfg)`: the current price big and coloured
with its label, today's average/min/max, the today+tomorrow SVG bar chart
(one bar per 15-minute slot, now marker, midnight line) and the cheapest
windows. Prices SHALL be displayed in the configured timezone, loaded with
stdlib `time` and `_ "time/tzdata"`.

#### Scenario: panel with data

- **WHEN** `electricity_prices` holds slots around now
- **THEN** the section is titled "Electricity cost" and shows the current
  price with label, today's
  avg/min/max, the chart and the cheapest windows

#### Scenario: no data

- **WHEN** `electricity_prices` is empty
- **THEN** the section shows "no data" and the rest of the page works

### Requirement: Daylight-saving days

The panel and chart SHALL handle daylight-saving days correctly: Finland's
spring-forward day (last Sunday of March, 23 h = 92 slots) and fall-back day
(last Sunday of October, 25 h = 100 slots). Tests SHALL generate the slot
timestamps from code by advancing 15 minutes in the display location across
the boundary date — never as literal fixture files with times in them (§0,
§6).

#### Scenario: 92 and 100 slot days

- **WHEN** slots are generated across each boundary date
- **THEN** the day holds exactly 92 and 100 slots
- **AND** the chart and window logic handle both without panicking or
  mis-aligning

### Requirement: SVG chart scaffolding

SVG chart generation SHALL live in `internal/web` (§4) as a small helper
that wraps caller-built geometry in a well-formed `<svg>` element, reusable
by the phase-7 WAN area chart and latency sparkline. The helper SHALL NOT
build phase-7 charts and SHALL handle empty content gracefully.

#### Scenario: well-formed output

- **WHEN** the helper wraps chart geometry, or empty content
- **THEN** the result is well-formed XML/SVG with no bars or markers for
  empty content
