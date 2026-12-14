# Spec Delta

## MODIFIED Requirements

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with add control, search box, edit-mode toggle and about placeholder),
the bookmark groups with their bookmarks, the server-rendered status checks
panel (one row per configured check: status dot, name, last latency, 24 h
uptime %; grouped by the check's optional `group` field), and the
server-rendered electricity panel (current price with its classification
label, today's average/min/max, the today+tomorrow SVG price chart and the
cheapest windows; "no data" or a degradation message when no prices are
stored or the panel's queries fail). Editing controls SHALL be plain HTML
forms so that creating, editing and deleting entries works with JavaScript
disabled; search filtering and drag-and-drop reordering require JavaScript.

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

#### Scenario: a failed price fetch does not break the page

- **WHEN** the price fetcher fails or the electricity panel's queries fail
- **THEN** `GET /` still returns 200 and the electricity section degrades
  (stale cached data, "no data" or a degradation message)

#### Scenario: page works without JavaScript

- **WHEN** the index page is rendered
- **THEN** creating, editing and deleting entries is possible through HTML
  forms alone, with no JavaScript required