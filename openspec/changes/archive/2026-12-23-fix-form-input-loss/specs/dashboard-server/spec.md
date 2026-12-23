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
and the four server-rendered MikroTik panels (Internet rates + public IP +
the 24 h WAN area SVG chart, wifi clients table, router health, new devices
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
- **THEN** the body contains the Internet, wifi clients, router health and
  new-devices sections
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
