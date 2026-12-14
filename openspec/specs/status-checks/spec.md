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

Every configured check SHALL run in its own goroutine. The default interval
is 30 s and the default timeout 5 s, both configurable per check; each run
SHALL be bounded by the check's timeout. All goroutines SHALL stop when the
server's shared context is cancelled. Each run SHALL insert exactly one row
into `check_results` (`check_name`, `checked_at`, `ok`, `latency_ms`,
`detail`, `cert_expires_at`) and SHALL log one line carrying the check name,
ok, latency and error.

#### Scenario: checks run repeatedly and stop on cancel

- **WHEN** the scheduler runs with a short interval and the context is
  cancelled
- **THEN** results are written while it runs and no new result appears
  after cancellation

#### Scenario: a hung target times out

- **WHEN** a check's target does not answer within the check's timeout
- **THEN** the run ends as down at the timeout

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
configured check, the dot, the name, the last latency, the uptime percentage
over the last 24 h computed from `check_results`, and a latency sparkline —
a small SVG polyline of the check's most recent results (the recorded
window: the last 24 results within 24 h, oldest first). Checks with a
`group` SHALL be rendered under that group; ungrouped checks SHALL be
rendered without a group heading. A check with no results in the window
renders "—" metrics and no sparkline. The sparkline geometry is
numbers-only (the `web.SVGDoc` contract).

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
