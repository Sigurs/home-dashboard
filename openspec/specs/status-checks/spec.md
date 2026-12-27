# status-checks Specification

## Purpose
TBD - created by archiving change phase-04-checks. Update Purpose after archive.

## Requirements

### Requirement: HTTP status check

The HTTP checker SHALL perform one GET request to the configured target.
The check is healthy when the response status is 200–399, or equals the
check's configured `expect_status` when one is set. It SHALL record the
request latency, and for HTTPS targets it SHALL also record when the server
certificate expires, taken from the TLS connection state. A check with
`tls_skip_verify` SHALL reach servers with certificates that fail
verification; without it, an unverifiable certificate SHALL make the check
fail. The client SHALL NOT follow redirects to another host.

#### Scenario: healthy and unhealthy responses

- **WHEN** an httptest server returns 200
- **THEN** the check is up with the request latency recorded
- **WHEN** the server returns 500
- **THEN** the check is down and the error detail names the status

#### Scenario: expect_status

- **WHEN** a check has `expect_status: 418` and the target returns 418
- **THEN** the check is up

#### Scenario: certificate expiry is recorded

- **WHEN** the target is an HTTPS server whose certificate is valid
- **THEN** the result row carries the certificate's expiry time

#### Scenario: self-signed certificate

- **WHEN** the target presents a self-signed certificate
- **THEN** the check fails without `tls_skip_verify`
- **AND** the check succeeds with `tls_skip_verify: true`

#### Scenario: redirects are not followed

- **WHEN** the target answers with a redirect to another host
- **THEN** the checker does not make a second request

### Requirement: TCP status check

The TCP checker SHALL open a TCP connection to the configured target and
close it. The check is up when the connection succeeds and down when it
fails, recording the connection latency.

#### Scenario: open port

- **WHEN** a local TCP listener is up
- **THEN** the check is up

#### Scenario: closed port

- **WHEN** nothing listens on the target port
- **THEN** the check is down with the dial error as detail

### Requirement: SSH banner check

The SSH checker SHALL open a TCP connection, read one line and never
authenticate. The check is up when the line starts with `SSH-` and down
otherwise.

#### Scenario: SSH banner

- **WHEN** a listener writes a line starting with `SSH-`
- **THEN** the check is up

#### Scenario: non-SSH banner

- **WHEN** a listener writes anything else or closes without a line
- **THEN** the check is down

### Requirement: Check scheduling

Every check in the database SHALL run in its own goroutine. The interval and
timeout come from the check's stored row, defaulting to 30 s and 5 s; each
run SHALL be bounded by the check's timeout, and a run that also reads host
metrics SHALL be bounded by that timeout once more for the metrics. The scheduler SHALL keep the
running set in sync with the stored check list: a check present in the
database but not running SHALL be started, and a check removed from the
database or whose definition changed SHALL have its goroutine stopped
(context cancellation) — the running set is reconciled when the server
starts and whenever a change is made through the check management routes.
All goroutines SHALL stop when the server's shared context is cancelled.
Each run SHALL insert exactly one row into `check_results` (`check_name`,
`checked_at`, `ok`, `latency_ms`, `detail`, `cert_expires_at`, and the host
metrics or their failure reason when the check has SNMP on) and SHALL log
one line carrying the check name, ok, latency and error, plus the metrics
outcome when the check has SNMP on.

#### Scenario: checks run repeatedly and stop on cancel

- **WHEN** the scheduler runs with a short interval and the context is
  cancelled
- **THEN** results are written while it runs and no new result appears
  after cancellation

#### Scenario: a hung target times out

- **WHEN** a check's target does not answer within the check's timeout
- **THEN** the run ends as down at the timeout

#### Scenario: a check added through the UI starts running

- **WHEN** a check is created through the check management routes while the
  scheduler runs
- **THEN** the new check's goroutine starts and writes result rows without
  a server restart

#### Scenario: a deleted check stops running

- **WHEN** a check is deleted through the check management routes while the
  scheduler runs
- **THEN** its goroutine stops and no new result rows appear under its name

#### Scenario: an edited check restarts with its new definition

- **WHEN** a stored check's target or interval is changed
- **THEN** the running goroutine is replaced by one using the new values,
  and results are recorded under the same check name

#### Scenario: metrics share the run's row and log line

- **WHEN** a check with SNMP on runs once
- **THEN** exactly one result row and one log line are written, and both carry
  the metrics outcome

### Requirement: Status classification

The panel SHALL classify each check as: green (up), red (down — hovering
the dot shows the error, via the `title` attribute) or yellow. A check is
yellow when its certificate expires in under 14 days or its last latency is
over the slow threshold (default 1000 ms, a constant in `internal/checks`).
Classification of the yellow rules SHALL be a pure function of the result
and a reference time.

#### Scenario: expiring certificate

- **WHEN** the certificate expires in 13 days
- **THEN** an otherwise-healthy check is yellow
- **WHEN** the certificate expires in 15 days
- **THEN** an otherwise-healthy check is green

#### Scenario: slow response

- **WHEN** a healthy check's latency exceeds the slow threshold
- **THEN** the check is yellow with the latency recorded

### Requirement: Status checks panel

The index page SHALL render a server-side status checks section: for every
check in the database, the dot, the name, the last latency, the uptime
percentage over the last 24 h computed from `check_results`, and a latency
sparkline — a small SVG polyline of the check's most recent results (the
recorded window: the last 24 results within 24 h, oldest first). Checks with
a `group` SHALL be rendered under that group; ungrouped checks SHALL be
rendered without a group heading. Checks are listed in their stored
`position` order. A check with no results in the window renders "—" metrics
and no sparkline. When the check-list read fails, the section SHALL degrade
to unknown dots and "—" metrics instead of failing the page. The sparkline
geometry is numbers-only (the `web.SVGDoc` contract).

#### Scenario: uptime percentage

- **WHEN** `check_results` holds 3 ok and 1 down result for a check within
  the last 24 h
- **THEN** the panel shows 75.0% uptime for that check

#### Scenario: grouped checks

- **WHEN** checks carry `group` values
- **THEN** the panel renders one heading per group with its checks, and a
  heading-less group for the ungrouped checks

#### Scenario: sparkline renders with results

- **WHEN** a check has at least two result rows within the sparkline window
- **THEN** its row contains an SVG sparkline of those latencies

#### Scenario: sparkline without enough results

- **WHEN** a check has fewer than two result rows in the sparkline window
- **THEN** its row renders "—" metrics (when it has no result at all) and no
  sparkline element

#### Scenario: history survives across the migration

- **WHEN** a check seeded from the config file has result rows from before
  the `checks` table existed
- **THEN** the panel shows its history, uptime and sparkline unchanged,
  because results are keyed by check name

### Requirement: Config seeding of checks

At startup the server SHALL import the `checks` list from the config file
into the `checks` table, inserting only the entries whose name is not yet
stored; stored entries are never overwritten. The database is the source of
truth afterwards: a check removed from the config file stays in the database
and keeps running until deleted through the UI. A config file without a
`checks` list is valid and seeds nothing.

#### Scenario: first startup seeds the config checks

- **WHEN** the server starts with an empty `checks` table and a config file
  listing checks
- **THEN** every configured check is stored with its configured values, and
  the scheduler runs them

#### Scenario: existing checks are not overwritten

- **WHEN** the server starts and the `checks` table already holds a check
  with the same name as one in the config file
- **THEN** the stored row keeps its values and no duplicate is inserted

#### Scenario: a config check removed after seeding keeps running

- **WHEN** a check seeded from the config file is deleted from the config
  file and the server restarts
- **THEN** the check is still stored and still runs, because the database is
  authoritative

### Requirement: Check management UI

The status checks section SHALL offer check management controls in edit
mode, following the shortlinks patterns: an add form, a per-check edit
popover (name, type, target, group, interval, timeout, expect status, TLS
skip verify, private, SNMP metrics on/off, SNMP host), a delete control with a confirmation prompt, and a
drag handle for reordering.

#### Scenario: add a check from the UI

- **WHEN** the owner submits the add form with a valid name, type and target
- **THEN** the check is stored, the page redirects back, and the check
  appears in the status checks section and starts running

#### Scenario: edit a check from the UI

- **WHEN** the owner edits a check's target through its edit popover and
  saves
- **THEN** the stored check is updated and the running scheduler uses the
  new target

#### Scenario: delete a check from the UI

- **WHEN** the owner confirms the delete prompt for a check
- **THEN** the check is removed from the `checks` table, stops running, and
  its existing `check_results` rows remain until the retention job removes
  them

#### Scenario: reorder checks by dragging

- **WHEN** the owner drags a check to a new position in edit mode
- **THEN** the new order is stored and the panel lists the checks in that
  order

#### Scenario: switch SNMP on from the UI

- **WHEN** the owner ticks a check's SNMP switch, fills in the host in the add
  form or the edit popover and saves
- **THEN** both are stored and pre-filled the next time the popover opens

### Requirement: Check management forms work without JavaScript

Add, edit and delete SHALL be plain HTML form POSTs wrapped in cross-origin
protection and answered with a redirect so a refresh never re-submits;
validation failures SHALL redirect back with an error message shown on the
page. Reordering requires JavaScript, like the other lists. While edit mode
is on, the live fragment refresh of the checks section SHALL be paused so an
in-progress edit is not replaced.

#### Scenario: duplicate name is rejected

- **WHEN** the owner submits a check whose name already exists
- **THEN** nothing is stored and the page shows a validation error naming
  the duplicate

#### Scenario: cross-origin POST is refused

- **WHEN** a check management POST arrives with a cross-origin Origin header
- **THEN** the server answers 403 and nothing changes

#### Scenario: an open edit survives the fragment refresh

- **WHEN** the owner has a check's edit popover open in edit mode and a
  fragment-refresh cycle elapses
- **THEN** the popover and its input are not replaced

### Requirement: Check definition validation

Stored checks SHALL be validated on create and update: the name is required,
1–100 characters and unique; the type SHALL be one of http, tcp or ssh; an
http target SHALL be an http or https URL (any other scheme, including
script-style URLs, is rejected); tcp and ssh targets SHALL be
`host:port`; the SNMP host SHALL be empty, a host, or `host:port` with a port
from 1 to 65535, without a URL scheme or path, and SHALL NOT be empty when SNMP
is on; interval and timeout SHALL parse as durations; and the expect
status SHALL be 0 (unset) or between 100 and 599. Validation failures SHALL
be reported as client errors without storing anything.

#### Scenario: script URL is rejected

- **WHEN** an http check is saved with a `javascript:` target
- **THEN** the save is rejected with a validation error and nothing is
  stored

#### Scenario: bad duration is rejected

- **WHEN** a check is saved with an interval that is not a duration
- **THEN** the save is rejected with a validation error

#### Scenario: defaults applied

- **WHEN** a check is created without interval or timeout
- **THEN** it is stored with the 30 s and 5 s defaults

#### Scenario: bad SNMP host is rejected

- **WHEN** a check is saved with the SNMP host `http://nas.lan/` or
  `nas.lan:99999`
- **THEN** the save is rejected with a validation error and nothing is stored

#### Scenario: SNMP on without a host is rejected

- **WHEN** a check is saved with SNMP on and an empty SNMP host
- **THEN** the save is rejected with a validation error and nothing is stored

### Requirement: Check state is readable without colour

The mark in front of a check SHALL have a different shape for up, warning, down
and unknown, in addition to its colour, and SHALL carry the state as text for
assistive technology.

#### Scenario: checks in different states

- **WHEN** the panel shows an up, a warning, a down and an unknown check
- **THEN** the four marks differ in shape
- **AND** each has a text label naming the check and its state

### Requirement: Rejected check forms keep their input

With JavaScript, when adding or editing a check fails, the form SHALL stay open with every field
as typed, including selections and checkboxes, and SHALL show the error as plain text inside the
form, announced to assistive technology. This applies to a validation error, a failed connection
and an unexpected response. A form SHALL NOT be sent again while a submission is in progress.

#### Scenario: http target without a scheme can be corrected

- **WHEN** the owner submits the add form with type http and the target `172.20.1.1:80`
- **THEN** nothing is stored, and the form stays open with all values and shows the validation
  error
- **AND** after the target is changed to `http://172.20.1.1:80`, submitting again stores the check

#### Scenario: rejected edit keeps the typed values

- **WHEN** the owner changes several fields of a stored check, one of them invalid, and saves
- **THEN** the form shows the error and the typed values, and the stored check is unchanged

#### Scenario: server cannot be reached

- **WHEN** the owner submits a check form and the connection fails
- **THEN** the form says that the change could not be confirmed and keeps the input

### Requirement: Check can be tested before saving

With JavaScript, the check add and edit forms SHALL offer a test control that runs the check once
with the values in the form and shows its state (up, warn or down, by the same rules as the
panel), latency and detail as plain text inside the form, announced to assistive technology. The
form SHALL stay open and unchanged. Without JavaScript the control SHALL NOT be shown.

#### Scenario: working target

- **WHEN** the owner fills in a reachable target and presses Test
- **THEN** the form shows "up" with the latency and detail, and all values stay as typed

#### Scenario: unreachable target

- **WHEN** the owner presses Test for a tcp target where nothing listens
- **THEN** the form shows "down" with the connection error

#### Scenario: form changed after a test

- **WHEN** a field changes while a test runs or after its result is shown
- **THEN** no result for the earlier values is shown

#### Scenario: dashboard cannot be reached

- **WHEN** the owner presses Test and the request to the dashboard fails
- **THEN** the form says that the test could not be run

### Requirement: Test uses the rules of a saved check

A test SHALL use the same defaults, validation and check code as a saved check, with two
exceptions: the name may be empty, and a name that is already taken is not an error. Invalid
values SHALL be answered with status 400 and the validation message, without connecting to the
target. SNMP metrics SHALL NOT be read.

#### Scenario: invalid target

- **WHEN** a test is requested for an http check with target `172.20.1.1:80`
- **THEN** the answer is 400 with the message that saving it would give

#### Scenario: empty name

- **WHEN** a test is requested with an empty name and otherwise valid values
- **THEN** the check runs and its result is returned

#### Scenario: SNMP switched on

- **WHEN** a test is requested with SNMP on and a valid SNMP host
- **THEN** the check runs and nothing is sent to the SNMP host

### Requirement: Test stores nothing

A test SHALL NOT create or change a check, write a result row or affect the running checks. The
target SHALL NOT be written to the log.

#### Scenario: nothing is left behind

- **WHEN** a test has run
- **THEN** the stored checks and results are the same as before, and the scheduler was not signalled

### Requirement: Tests are limited

The test route SHALL refuse cross-origin requests with status 403. Connecting and waiting for the
answer SHALL each end after the check's timeout, at most 10 seconds. At most four tests SHALL run
at a time; a further one SHALL be answered with status 429 and a message. An HTTP or TCP test
SHALL stop when the client disconnects.

#### Scenario: long timeout

- **WHEN** a test with a timeout of 10 minutes is run against a server that never answers
- **THEN** the test ends as down at the 10-second limit, and the detail names that limit

#### Scenario: too many tests

- **WHEN** four tests are running and another is requested
- **THEN** it is answered with 429 at once, and tests are accepted again when one has ended

#### Scenario: cross-origin request

- **WHEN** a test request arrives with a cross-origin Origin header
- **THEN** the answer is 403 and no connection to the target is made

### Requirement: Test answer reveals no more than a saved check

The answer to a test SHALL hold only the state, the latency and the first 200 characters of the
detail a saved check would show, plus a note when the 10-second limit cut the timeout.

#### Scenario: response body is not returned

- **WHEN** an http target answers with a body
- **THEN** the test's answer contains the response status and nothing of the body

### Requirement: Check durations are positive

A check's interval and timeout SHALL each be greater than zero. Creating, updating or testing a
check with another value SHALL be rejected as a client error whose message names the field and the
value, without storing anything or connecting to the target.

#### Scenario: zero or negative interval

- **WHEN** a check is created or updated with the interval `0s` or `-5s`
- **THEN** the save is rejected with a message naming the interval, and nothing is stored

#### Scenario: zero or negative timeout

- **WHEN** a check is created or updated with the timeout `0s` or `-1s`
- **THEN** the save is rejected with a message naming the timeout, and nothing is stored

#### Scenario: test of a check

- **WHEN** a test is requested for a check with the interval or timeout `0s`
- **THEN** the answer is 400 with the message that saving it would give, and no connection is made

### Requirement: A stored check that cannot run does not affect the rest

A stored check whose interval or timeout is zero or negative SHALL NOT be run, and SHALL be logged
as an error naming the check, the field and the value. The server and all other checks SHALL keep
running. The check SHALL stay listed on the panel, where it can be edited and deleted.

#### Scenario: server starts with such a check

- **WHEN** the server starts and one stored check has the interval `0s`
- **THEN** the server keeps running, the other checks write results, and this check writes none

#### Scenario: check is corrected

- **WHEN** the owner changes the interval of such a check to a positive duration and saves
- **THEN** the check starts running without a server restart

#### Scenario: check is deleted

- **WHEN** the owner deletes such a check
- **THEN** it is removed, and the other checks keep running

### Requirement: Check count in the panel title

The title of the status checks panel SHALL show how many checks are up and how many there are, for
example "6/7 up". Every check that is not down SHALL count as up, an unknown one included. The count
SHALL be muted when no check is down and red otherwise. Without checks there SHALL be no count. It
SHALL be part of the checks fragment.

#### Scenario: no check is down

- **WHEN** the panel shows an up, a warning and an unknown check
- **THEN** the title shows "3/3 up" in the muted colour

#### Scenario: a check is down

- **WHEN** one of seven checks is down
- **THEN** the title shows "6/7 up" in red

#### Scenario: no checks

- **WHEN** no check is stored
- **THEN** the title shows no count

#### Scenario: a check goes down while the page is open

- **WHEN** a check goes down and the checks section is refreshed
- **THEN** the title shows the new count without a page load
