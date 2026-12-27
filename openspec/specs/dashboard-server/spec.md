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
bar (with search box, edit-mode toggle, an add control in edit mode only and
an about link — the ⓘ icon at the right end pointing at `/about`),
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

#### Scenario: no summary tiles

- **WHEN** the index page is rendered
- **THEN** the panels directly follow the top bar, without a row of summary tiles

### Requirement: Tokyo Night theme

The index and about pages SHALL be styled with the shared theme, which defines
the Tokyo Night palette from PLAN.md §8 as CSS custom properties on the root
element, using exactly those colours (`--nc-bg`, `--nc-bg-dark`, `--nc-bg-hl`,
`--nc-border`, `--nc-fg`, `--nc-fg-dim`, `--nc-comment`, `--nc-blue`,
`--nc-cyan`, `--nc-green`, `--nc-yellow`, `--nc-orange`, `--nc-red`,
`--nc-magenta`, `--nc-teal`). Colours derived from them SHALL be custom
properties in the same block, and the stylesheets SHALL contain no other colour
literals.

#### Scenario: theme colours are custom properties

- **WHEN** the theme's stylesheet and `/static/app.css` are served
- **THEN** the theme's stylesheet contains a `:root` block defining all fifteen
  Tokyo Night custom properties
- **AND** neither stylesheet contains hexadecimal or `rgb()`/`rgba()` colours
  outside a `:root` block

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
`Referrer-Policy: same-origin`. Vendored scripts (SortableJS under
`web/static/vendor/`) are served from the same origin, so the `script-src
'self'` policy still allows them.

The referrer policy SHALL let the dashboard's own forms pass the cross-site
write protection when the page is opened over plain http under any hostname or
IP address, and SHALL NOT reveal the dashboard's address to other sites. A
data-changing request with `Origin: null` SHALL be rejected with HTTP 403 when
it carries no `Sec-Fetch-Site` header.

#### Scenario: headers are present on every response

- **WHEN** a client requests any path (page, static file, API or health)
- **THEN** the response contains the Content-Security-Policy,
  X-Content-Type-Options and Referrer-Policy headers with the §6 values

#### Scenario: vendored script is allowed by the CSP

- **WHEN** the page loads `/static/vendor/sortable/sortable.min.js`
- **THEN** the request is served from the same origin and is not blocked by
  the Content-Security-Policy

#### Scenario: form submitted over plain http under a hostname or IP

- **WHEN** the page is opened over plain http under a hostname or IP address
  other than localhost and the browser itself submits one of its forms
- **THEN** the request is processed normally, with or without JavaScript

#### Scenario: opaque origin is refused

- **WHEN** a client sends a data-changing POST with `Origin: null` and no
  `Sec-Fetch-Site` header
- **THEN** the response status is 403 and no data changes

#### Scenario: outgoing link does not reveal the dashboard

- **WHEN** the user follows a link from the dashboard to another site
- **THEN** the request to that site carries no `Referer` header

### Requirement: Live fragment refresh

Every live section (status checks, electricity, internet,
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
  removed `health` and `tiles`
- **THEN** the response status is 404

#### Scenario: live elements advertise their refresh interval

- **WHEN** the index page is rendered
- **THEN** every live section element carries a `data-refresh` interval and
  a `data-fragment` name matching the fragment set

#### Scenario: fragments do not break the no-JS page

- **WHEN** the index page is rendered with JavaScript disabled
- **THEN** every section renders inline as it did before, and the fragment
  endpoints change nothing about that

### Requirement: Search hides what does not match

While the search box holds text, short links and bookmarks that do not contain it
SHALL NOT be visible, and neither SHALL a group in which nothing matches.

#### Scenario: filter by text

- **WHEN** the owner types text that matches one bookmark
- **THEN** only that bookmark and its group stay visible
- **AND** clearing the box shows everything again

### Requirement: Outdated live sections are marked

With JavaScript, when a refresh of a live section fails and its last successful update is at least
three refresh intervals and at least one minute ago, the section SHALL show "last updated N min
ago" and lose its colours. Each further failure SHALL update the text. The next successful refresh
SHALL remove both. The page load counts as an update. The text SHALL NOT move the section's
content, and the section's text SHALL keep a contrast of at least 4.5:1.

#### Scenario: server goes away

- **WHEN** the dashboard server stops while the page is open
- **THEN** within five minutes every live section says when it was last updated and has lost its
  colours, and the number of minutes grows while the server stays away

#### Scenario: single failure

- **WHEN** one refresh of a section fails and the next one succeeds
- **THEN** the section is never marked

#### Scenario: server comes back

- **WHEN** a section is marked and a refresh succeeds
- **THEN** the section shows the new content in colour and without the text

#### Scenario: error response

- **WHEN** refreshes of a section keep answering with an error status
- **THEN** the section keeps its last content and is marked like after a failed connection

### Requirement: A hanging refresh counts as failed

A refresh that has not completed within 10 seconds SHALL be abandoned and count as failed, and the
section SHALL be refreshed again after its interval.

#### Scenario: server accepts connections but does not answer

- **WHEN** the server stops answering without closing connections, and later answers again
- **THEN** the sections are marked in the meantime, and are updated and unmarked afterwards without
  a page reload

### Requirement: Edit mode does not mark sections

The pause of the refresh in edit mode SHALL NOT count as a failure. After edit mode ends, the next
refresh SHALL decide. While edit mode is on, a section marked before SHALL show its colours, so
that forms in it look and work as usual, and SHALL keep its text.

#### Scenario: long edit

- **WHEN** edit mode is on for ten minutes while the server is reachable, and is then turned off
- **THEN** no section is marked, neither during nor after edit mode

#### Scenario: server lost during edit mode

- **WHEN** the server goes away while edit mode is on, and edit mode is turned off after ten minutes
- **THEN** each section is marked when its first refresh after that fails

### Requirement: Pull request panel on the index page

The index page SHALL show the pull request panel directly below the todos panel, in the same
column and with the same width, on every screen size. A long list SHALL scroll inside the
panel. The panel SHALL render without JavaScript.

#### Scenario: panel is present

- **WHEN** the index page is rendered, with GitHub configured or not
- **THEN** the body contains the pull request section with its rows or a message

#### Scenario: long list

- **WHEN** 40 pull requests are open
- **THEN** the panel keeps its maximum height and its list scrolls, also with the keyboard

### Requirement: Router panel placement

In windows at least 1280 px wide the Internet panel SHALL be directly below the
electricity panel, with new devices below it and wifi clients beside both,
starting level with Internet. From 801 to 1279 px wifi clients SHALL be directly
below the pull request panel, with only the normal gap between them, and status
checks, electricity, Internet and new devices SHALL be stacked on the right, each
as tall as its content, whatever the height of the left column. In both, wifi
clients SHALL be as tall as its content, and opening a list in a router panel
SHALL NOT change the size or position of any other panel. In narrower windows the
order SHALL be Internet, wifi clients, new devices.

#### Scenario: wide window

- **WHEN** the index page is shown 1280 or 1440 px wide
- **THEN** Internet is directly below the electricity panel, new devices is
  below Internet, and wifi clients is beside them, level with Internet

#### Scenario: opening the client list

- **WHEN** the wifi client list is opened in a window 1440 or 1000 px wide
- **THEN** only the wifi clients panel changes its size

#### Scenario: medium window

- **WHEN** the index page is shown 1000 or 1279 px wide
- **THEN** wifi clients is on the left, directly below the pull request panel,
  and status checks, electricity, Internet and new devices are stacked in that
  order on the right

#### Scenario: medium window with a short left column

- **WHEN** the index page is shown 1000 px wide and the pull request panel ends
  above the end of the electricity panel
- **THEN** the space between the pull request panel and wifi clients is the
  normal gap between panels

#### Scenario: medium window with a long left column

- **WHEN** the index page is shown 1000 px wide and the pull request panel ends
  below the end of the new devices panel
- **THEN** status checks, electricity, Internet and new devices keep the height
  of their content, with the normal gap between them

#### Scenario: narrow window

- **WHEN** the index page is shown 400 px wide
- **THEN** Internet, wifi clients and new devices are stacked in that order

### Requirement: Panels in the first row are not clipped

The title, the "last updated" text, the edit controls and the focus outlines of a panel directly
below the top bar SHALL be fully visible while the page is not scrolled.

#### Scenario: outdated panel in the first row

- **WHEN** the status checks panel is marked as outdated in a window 390, 1000, 1279, 1280 or 1440 px wide
- **THEN** its title, with the count, and its "last updated" text are fully visible and do not overlap

#### Scenario: edit controls in the first row

- **WHEN** edit mode is on and a control of the first bookmark group has keyboard focus
- **THEN** the control and its outline are fully visible

### Requirement: Names and prices fit their column

In windows at least 375 px wide the names of the status checks, also in edit mode, and the titles of the todos
SHALL wrap between words; only a word longer than the space for it SHALL break. In edit mode a check's row SHALL
hide its sparkline to make room. With three columns the "Cheapest" table SHALL NOT make the main area scroll
sideways.

#### Scenario: edit mode in a narrow column

- **WHEN** edit mode is on, a check is named "Raspberry Pi" and the window is 390, 1279 or 1280 px wide
- **THEN** no word of the name is broken, and the row shows the latency, the uptime and the edit controls

#### Scenario: leaving edit mode

- **WHEN** edit mode is turned off
- **THEN** the sparklines are visible again

#### Scenario: a todo in the narrowest of three columns

- **WHEN** the todo "Test the backup restore" has a due date and the priority medium, and the window is 1280 px wide
- **THEN** its title wraps between words only

#### Scenario: cheapest hours in the narrowest of three columns

- **WHEN** the window is 1280 px wide
- **THEN** the "Cheapest" table is inside its panel and the main area does not scroll sideways
