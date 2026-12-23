# Spec Delta

## MODIFIED Requirements

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with search box, edit-mode toggle, an add control in edit mode only and
an about link — the ⓘ icon at the right end pointing at `/about`), the summary
tiles row
(electricity price, WAN rates, checks up/total, wifi and new-device counts),
the bookmark groups with their bookmarks, the todos panel rendered directly
under the bookmark groups in the left column (one row per todo: title,
optional due date with fixed urgency colour coding, priority badge and done
state; a compact quick-add row and the per-item controls — drag handle, done
toggle, edit, delete — are always visible, outside edit mode; completed todos
hidden by default behind a "Show completed" disclosure, the only reveal path;
an empty-state message when no todos exist), the server-rendered status checks
panel (one row per configured check: status dot, name, last latency, 24 h
uptime % and a latency sparkline of the check's recent results; grouped by the
check's optional `group` field), the server-rendered electricity panel
(current price with its classification label, today's average/min/max, the
today+tomorrow SVG price chart and the cheapest windows; "no data" or a
degradation message when no prices are stored or the panel's queries fail),
and the three server-rendered MikroTik panels (Internet rates + public IP +
the 24 h WAN area SVG chart, wifi clients table, new devices
with acknowledge buttons; "router unreachable" with the last error when the
poller cannot reach the router, and a degradation message when the panels'
database queries fail). The WAN area chart renders an empty-state message when
fewer than two `wan_samples` rows exist in the last 24 h. Editing controls
SHALL be plain HTML forms so that creating, editing and deleting entries works
with JavaScript disabled; search filtering, drag-and-drop reordering and live
fragment refresh require JavaScript. The acknowledge buttons are plain form
POSTs, so acknowledging a device also works without JavaScript. The about
link is a plain anchor, so reaching the about page works without JavaScript
too.

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet and contains
  the seeded short-link titles

#### Scenario: top bar links to the about page

- **WHEN** the index page is rendered
- **THEN** the top bar's right end contains an anchor linking to `/about`
  (the ⓘ icon), replacing the phase-3 disabled placeholder
- **AND** the link needs no JavaScript to work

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
- **THEN** the body contains the Internet, wifi clients and new-devices
  sections, and no router health section
- **AND** the page no longer lists internet, wifi or router panels among the
  ones that "arrive in later phases"

#### Scenario: todos panel is present

- **WHEN** the index page is rendered
- **THEN** the body contains the todos section directly under the bookmark
  groups, listing the stored todos with their urgency-coded due dates and
  priority badges, its always-visible quick-add row and per-item controls,
  or an empty-state message when no todos exist

#### Scenario: a failed price fetch does not break the page

- **WHEN** the price fetcher fails or the electricity panel's queries fail
- **THEN** `GET /` still returns 200 and the electricity section degrades
  (stale cached data, "no data" or a degradation message)

#### Scenario: an unreachable router does not break the page

- **WHEN** the MikroTik router is unreachable or the router panels' database
  queries fail
- **THEN** `GET /` still returns 200 and the router sections degrade ("router
  unreachable" with the last error or an unavailable message)

#### Scenario: page works without JavaScript

- **WHEN** the index page is rendered
- **THEN** creating, editing and deleting entries is possible through HTML
  forms alone, with no JavaScript required

### Requirement: Live fragment refresh

Every live section (the tiles row, status checks, electricity, internet,
wifi, new devices and pull requests — the recorded fragment set) SHALL be rendered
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

- **WHEN** a client requests `GET /fragment/<anything-else>`, including the
  removed `health`
- **THEN** the response status is 404

#### Scenario: live elements advertise their refresh interval

- **WHEN** the index page is rendered
- **THEN** every live section element carries a `data-refresh` interval and
  a `data-fragment` name matching the fragment set

#### Scenario: fragments do not break the no-JS page

- **WHEN** the index page is rendered with JavaScript disabled
- **THEN** every section renders inline as it did before, and the fragment
  endpoints change nothing about that

## ADDED Requirements

### Requirement: Router panel placement

In windows wider than 1100 px the Internet panel SHALL be directly below the
electricity panel, with new devices below it and wifi clients beside both. From
801 to 1100 px wifi clients SHALL be on the left, with Internet and new devices
stacked on the right. In both, wifi clients SHALL span the height of the other
two, leaving no empty grid cell. In narrower windows the order SHALL be
Internet, wifi clients, new devices.

#### Scenario: wide window

- **WHEN** the index page is shown 1440 px wide
- **THEN** Internet is directly below the electricity panel, new devices is
  below Internet, and wifi clients spans both rows beside them

#### Scenario: medium window

- **WHEN** the index page is shown 1000 px wide
- **THEN** wifi clients is on the left and spans both rows, with Internet above
  new devices on the right

#### Scenario: narrow window

- **WHEN** the index page is shown 400 px wide
- **THEN** Internet, wifi clients and new devices are stacked in that order
