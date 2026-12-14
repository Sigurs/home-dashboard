# dashboard-server Specification

## Purpose
The HTTP surface of the home dashboard: a health endpoint used by the compose
setup and a minimal index page that already carries the Tokyo Night theme all
later panels build on.

## Requirements

### Requirement: Health endpoint

The server SHALL serve `GET /healthz` and return HTTP 200 with an empty body
only when a database ping succeeds; otherwise it SHALL return HTTP 503. (The
phase-1 static 200 is replaced by the database-ping gate from PLAN.md §6.)

#### Scenario: health check succeeds

- **WHEN** a client sends `GET /healthz` and the database ping succeeds
- **THEN** the response status is 200

#### Scenario: database unreachable

- **WHEN** a client sends `GET /healthz` and the database ping fails
- **THEN** the response status is 503

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with add control, search box, edit-mode toggle and about placeholder),
the bookmark groups with their bookmarks, the server-rendered status checks
panel (one row per configured check: status dot, name, last latency, 24 h
uptime %; grouped by the check's optional `group` field), the
server-rendered electricity panel (current price with its classification
label, today's average/min/max, the today+tomorrow SVG price chart and the
cheapest windows; "no data" or a degradation message when no prices are
stored or the panel's queries fail), and the four server-rendered MikroTik
panels (Internet rates + public IP, wifi clients table, router health, new
devices with acknowledge buttons; "router unreachable" with the last error
when the poller cannot reach the router, and a degradation message when the
panels' database queries fail). The 24 h WAN area chart slot stays marked
with a template comment for phase 7. Editing controls SHALL be plain HTML
forms so that creating, editing and deleting entries works with JavaScript
disabled; search filtering and drag-and-drop reordering require JavaScript.
The acknowledge buttons are plain form POSTs, so acknowledging a device also
works without JavaScript.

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

### Requirement: Tokyo Night theme

The index page SHALL be styled with the Tokyo Night palette from PLAN.md §8,
defined as CSS custom properties on the root element, using exactly those
colours (`--bg`, `--bg-dark`, `--bg-hl`, `--border`, `--fg`, `--fg-dim`,
`--comment`, `--blue`, `--cyan`, `--green`, `--yellow`, `--orange`, `--red`,
`--magenta`, `--teal`) and no other colour literals in the stylesheet.

#### Scenario: theme colours are custom properties

- **WHEN** the stylesheet `web/static/app.css` is served at `GET /static/app.css`
- **THEN** the response contains a `:root` block defining all fifteen Tokyo
  Night custom properties
- **AND** the stylesheet contains no colour literals outside that block

### Requirement: Request logging

The server SHALL emit one structured JSON log line per HTTP request (PLAN.md
§6 cross-cutting) containing at least the method, path, response status and
handling duration.

#### Scenario: a request is logged

- **WHEN** a client sends `GET /healthz`
- **THEN** exactly one JSON log line is written with the method `GET`, the
  path `/healthz`, status 200 and a duration

### Requirement: healthcheck subcommand

The dashboard binary SHALL provide a `healthcheck` subcommand (the distroless
runtime image has no curl) that exits 0 when the database ping succeeds and
non-zero otherwise, using the same configuration as the server.

#### Scenario: subcommand reports database health

- **WHEN** `/dashboard healthcheck` runs against a reachable database
- **THEN** the exit code is 0
- **AND** when the database is unreachable the exit code is non-zero

### Requirement: Security headers

Every HTTP response SHALL carry the security headers from PLAN.md §6:
`Content-Security-Policy: default-src 'self'; img-src * data:;
style-src 'self'; script-src 'self'`, `X-Content-Type-Options: nosniff` and
`Referrer-Policy: no-referrer`. Vendored scripts (SortableJS under
`web/static/vendor/`) are served from the same origin, so the `script-src
'self'` policy still allows them.

#### Scenario: headers are present on every response

- **WHEN** a client requests any path (page, static file, API or health)
- **THEN** the response contains the Content-Security-Policy,
  X-Content-Type-Options and Referrer-Policy headers with the §6 values

#### Scenario: vendored script is allowed by the CSP

- **WHEN** the page loads `/static/vendor/sortable/sortable.min.js`
- **THEN** the request is served from the same origin and is not blocked by
  the Content-Security-Policy
