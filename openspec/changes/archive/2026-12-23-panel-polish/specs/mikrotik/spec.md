# Spec Delta

## MODIFIED Requirements

### Requirement: Read-only MikroTik REST client

The dashboard SHALL talk to the router over a REST client that authenticates
with HTTP Basic auth using the configured `mikrotik.user` and
`mikrotik.password`, verifies TLS according to `mikrotik.ca_file` (custom
certificate authority) or skips verification only when
`mikrotik.insecure_skip_verify` is true (default false), applies a 5-second
client timeout, and performs READ-ONLY GET requests only — no request URL
other than the configured `mikrotik.base_url` plus the fixed `/rest/...`
endpoint paths (no user-controlled URLs), and no redirects followed (the
phase-4/5 `CheckRedirect` pattern). The client SHALL parse the field shapes
of the verified REST field reference: list endpoints answer JSON arrays,
the WAN interface answers `rx-byte`/`tx-byte`, the address menu answers
CIDR-form `address`, DHCP dynamic leases carry the
assigned IP in `active-address` (static leases in `address`), and the
registration-table signal fields differ per `wifi_source` (`signal` for
`wifi`, `signal-strength` for `wireless`, `tx-signal`/`rx-signal` for
`capsman`). Basic-auth credentials SHALL never appear in logs.

#### Scenario: client requests carry Basic auth

- **WHEN** the client polls a router that requires authentication
- **THEN** every `/rest/...` request carries an `Authorization: Basic …`
  header built from the configured user and password
- **AND** the credentials are never written to the log

#### Scenario: redirects are not followed

- **WHEN** the router answers a poll request with a 3xx redirect
- **THEN** the client does not contact the redirect target and treats the
  answer as a failed poll

#### Scenario: TLS verification follows the configuration

- **WHEN** the router presents a certificate that the client's trust store
  does not cover
- **THEN** with the defaults (`insecure_skip_verify` false, no `ca_file`)
  the poll fails
- **AND** with `insecure_skip_verify` true, or with `ca_file` set to the
  router's CA, the poll succeeds

### Requirement: Poller lifecycle

The poller SHALL run as a goroutine on the server's shared shutdown context
(the `checks`/`electricity` `Start` pattern), polling once immediately and
then once per `mikrotik.poll_interval` (default 10 s), until the context is
cancelled. Each cycle SHALL fetch the configured WAN interface counters, the public IP, the registration
table for the configured `wifi_source` and the DHCP lease list. The poller
SHALL emit exactly one log line per cycle: Info when ok (with item counts),
Warn when the router is unreachable or a poll fails (with the error detail).
The poller SHALL keep the last error in memory for the panels and the last
successful snapshot for the live display.

#### Scenario: poll cycle is logged

- **WHEN** one poll cycle completes, successfully or not
- **THEN** exactly one log line is emitted for it, with the ok flag and, on
  failure, the error detail

#### Scenario: shutdown stops the poller

- **WHEN** the shared context is cancelled
- **THEN** the poller returns and issues no further requests

#### Scenario: only displayed data is requested

- **WHEN** one poll cycle completes against a reachable router
- **THEN** the router received no request under `/rest/system/`

### Requirement: Router unreachable degrades the panels

While the router is unreachable the poller SHALL keep the last error in
memory and the three router panels SHALL show "router unreachable" with that
error, while the rest of the page (short links, bookmarks, checks,
electricity) keeps rendering with HTTP 200. A failed panel database query
SHALL degrade the router sections to an unavailable message, never fail the
page.

#### Scenario: unreachable router keeps the page alive

- **WHEN** the router cannot be reached and `GET /` is requested
- **THEN** the response is 200 and the router panels show "router
  unreachable" with the last error text

## REMOVED Requirements

### Requirement: Four server-rendered panels

**Reason**: The Router health panel is removed; SNMP host metrics cover its most important values.
**Migration**: The other three panels continue unchanged under "Server-rendered router panels" and
"WAN traffic chart". For CPU and memory of the router, use a status check with SNMP on.

## ADDED Requirements

### Requirement: Server-rendered router panels

The index page SHALL render three router panels server-side: **Internet** with
the current rx/tx rates in Mbit/s with one decimal, the public IP (CIDR prefix
stripped) and the WAN traffic chart; **Wifi clients** with the table described
in the wifi requirement; and **New devices** with the collapsible list
described in the device-tracking requirement.

#### Scenario: panels render with fixture data

- **WHEN** the index page is rendered with a reachable poller
- **THEN** the Internet panel shows rates in Mbit/s and the public IP, the
  wifi table is sorted with a count, and the new-devices list shows the fresh
  devices

### Requirement: WAN traffic chart

The Internet panel SHALL show a 24 h SVG area chart of the rx (cyan) and tx
(magenta) rates from `wan_samples`, coloured through CSS classes because SVG
`fill` cannot use `var()`, and scaled to the maximum rate in the window with a
floor so quiet data is not amplified. The chart geometry SHALL be numbers-only
(the `web.SVGDoc` contract). With fewer than two sample rows in the window an
empty-state message SHALL replace the chart.

#### Scenario: WAN chart with enough samples

- **WHEN** `wan_samples` holds at least two rows in the last 24 h and the
  index page is rendered
- **THEN** the Internet panel contains an SVG area chart with rx and tx area
  elements

#### Scenario: WAN chart without samples

- **WHEN** `wan_samples` holds fewer than two rows in the last 24 h
- **THEN** the Internet panel renders an empty-state message instead of a
  chart, and the page still returns 200
