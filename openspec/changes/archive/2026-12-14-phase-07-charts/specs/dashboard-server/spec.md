# Spec Delta

## MODIFIED Requirements

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with add control, search box, edit-mode toggle and about placeholder),
the summary tiles row (electricity price, WAN rates, checks up/total, wifi and
new-device counts), the bookmark groups with their bookmarks, the
server-rendered status checks panel (one row per configured check: status
dot, name, last latency, 24 h uptime % and a latency sparkline of the check's
recent results; grouped by the check's optional `group` field), the
server-rendered electricity panel (current price with its classification
label, today's average/min/max, the today+tomorrow SVG price chart and the
cheapest windows; "no data" or a degradation message when no prices are
stored or the panel's queries fail), and the four server-rendered MikroTik
panels (Internet rates + public IP + the 24 h WAN area SVG chart, wifi
clients table, router health, new devices with acknowledge buttons; "router
unreachable" with the last error when the poller cannot reach the router, and
a degradation message when the panels' database queries fail). The WAN area
chart renders an empty-state message when fewer than two `wan_samples` rows
exist in the last 24 h. Editing controls SHALL be plain HTML forms so that
creating, editing and deleting entries works with JavaScript disabled; search
filtering, drag-and-drop reordering and live fragment refresh require
JavaScript. The acknowledge buttons are plain form POSTs, so acknowledging a
device also works without JavaScript.

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet and contains
  the seeded short-link titles

#### Scenario: status checks panel is present

- **WHEN** the index page is rendered with checks configured
- **THEN** the body contains the status checks section with one row per
  configured check
- **AND** the page no longer lists status checks among the panels that
  "arrive in later phases"

#### Scenario: electricity panel is present

- **WHEN** the index page is rendered
- **THEN** the body contains the electricity section — with prices when
  `electricity_prices` holds slots around now, otherwise with a "no data"
  message
- **AND** the page no longer lists electricity among the panels that "arrive
  in later phases"

#### Scenario: router panels are present

- **WHEN** the index page is rendered
- **THEN** the body contains the Internet, wifi clients, router health and
  new-devices sections
- **AND** the page no longer lists internet, wifi or router panels among the
  ones that "arrive in later phases"

#### Scenario: a failed price fetch does not break the page

- **WHEN** the price fetcher fails or the electricity panel's queries fail
- **THEN** `GET /` still returns 200 and the electricity section degrades
  (stale cached data, "no data" or a degradation message)

#### Scenario: an unreachable router does not break the page

- **WHEN** the MikroTik router is unreachable or the router panels' database
  queries fail
- **THEN** `GET /` still returns 200 and the router sections degrade ("router
  unreachable" with the last error, or an unavailable message)

#### Scenario: page works without JavaScript

- **WHEN** the index page is rendered
- **THEN** creating, editing and deleting entries is possible through HTML
  forms alone, with no JavaScript required

## ADDED Requirements

### Requirement: Summary tiles row

The index page SHALL render a summary tiles row above the panels (§7):
⚡ the current electricity price with its class label, ↓/↑ the current WAN
rx/tx rates in Mbit/s, ● the status checks up/total count plus the first
down check's name when any check is down, and 📶 the wifi client count plus
the new-devices count. The tiles SHALL be built server-side from the same
panel data the page renders (no re-query of the router) and SHALL degrade
individually: an unavailable or unreachable source renders "—" with a short
hint instead of failing the tile or the page.

#### Scenario: tiles render with data

- **WHEN** the index page is rendered with electricity prices, router rates
  and check results available
- **THEN** the body contains the tiles row with the price in c/kWh, the WAN
  rates in Mbit/s and the checks up/total count

#### Scenario: a source is unavailable

- **WHEN** the router is unreachable or a panel's data is unavailable
- **THEN** the affected tile(s) render "—" with a hint and the page still
  returns 200

### Requirement: Live fragment refresh

Every live section (the tiles row, status checks, electricity, internet,
wifi, health and new devices — the recorded fragment set) SHALL be rendered
both inline on the index page and as a standalone HTML fragment at
`GET /fragment/<name>`, rendered from the same named template partial. Each
fragment endpoint SHALL be a read-only same-origin GET returning 200 with
the section's HTML; an unknown fragment name SHALL return 404. The electricity
fragment SHALL contain "c/kWh" (§10 smoke check 2). Live elements SHALL
carry `data-refresh="N"` and `data-fragment="<name>"` attributes; the client
script SHALL replace such an element's content with a fresh fetch of its
fragment every N seconds without piling up overlapping fetches, using only
same-origin requests (CSP-safe). Without JavaScript every section SHALL
still render server-side — the fragment refresh is progressive enhancement
only.

#### Scenario: fragments are served

- **WHEN** a client requests `GET /fragment/<name>` for a name in the
  fragment set
- **THEN** the response status is 200 and the body is that section's HTML
  (the electricity fragment contains "c/kWh" when prices are stored)

#### Scenario: unknown fragment name

- **WHEN** a client requests `GET /fragment/<anything-else>`
- **THEN** the response status is 404

#### Scenario: live elements advertise their refresh interval

- **WHEN** the index page is rendered
- **THEN** every live section element carries a `data-refresh` interval and
  a `data-fragment` name matching the fragment set

#### Scenario: fragments do not break the no-JS page

- **WHEN** the index page is rendered with JavaScript disabled
- **THEN** every section renders inline as it did before, and the fragment
  endpoints change nothing about that