# mikrotik Specification

## Purpose
TBD - created by archiving change phase-06-mikrotik. Update Purpose after archive.

## Requirements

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
`/rest/system/resource` values are strings including raw byte-count memory
strings, the health menu is a `{name, value, type}` list whose temperature
entry name varies by device, the WAN interface answers `rx-byte`/`tx-byte`,
the address menu answers CIDR-form `address`, DHCP dynamic leases carry the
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
cancelled. Each cycle SHALL fetch the system resource, the system health
list, the configured WAN interface counters, the public IP, the registration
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

### Requirement: Traffic rate and wan_samples

The poller SHALL compute the WAN traffic rate from the change in the
interface byte counters divided by the elapsed time since the previous
sample. When a counter goes DOWN between two samples (counter reset after a
reboot), the sample SHALL be skipped — no negative or garbage rate — and the
last good rate SHALL be retained in memory for the live display (recorded
choice). The poller SHALL write one 1-minute-average row per minute into
`wan_samples` keyed by `sampled_at` — the minute bucket is the UTC minute
truncation of the sample time, and the stored row is the running average of
the rates observed inside that minute (upsert on conflict).

#### Scenario: rising counters produce a rate

- **WHEN** two consecutive samples see higher rx/tx byte counters
- **THEN** the rate is `(delta bytes × 8) / elapsed seconds` in bit/s, and
  the live display shows it in Mbit/s with one decimal

#### Scenario: counter reset skips the sample

- **WHEN** the second sample's byte counter is lower than the first
- **THEN** no rate is computed or written for that cycle and the last good
  rate is retained unchanged

#### Scenario: one row per minute

- **WHEN** several poll cycles land inside the same UTC minute
- **THEN** `wan_samples` holds a single row for that minute whose value is
  the average of the rates observed in it

### Requirement: Wifi clients joined with DHCP leases

The wifi clients panel SHALL join the registration-table entries to the
DHCP leases by MAC address and display one row per registration entry. The
display name SHALL be the lease `comment` when set, else the lease
`host-name`, else the MAC address. Rows SHALL be sorted by name. The
signal, rate, uptime and band columns SHALL be filled from the fields the
configured `wifi_source` provides (per the field reference; a source without
a field renders "—"). The dynamic lease's assigned address SHALL come from
`address` with an `active-address` fallback. The panel SHALL show a count of
the clients (in the section heading; the summary tile is phase 7).

#### Scenario: names resolve comment over host-name over MAC

- **WHEN** a registration entry matches a lease that has a comment, another
  matches a lease with only a host-name, and a third matches no lease
- **THEN** the rows display the comment, the host-name and the MAC address
  respectively, sorted by that name

#### Scenario: count is shown

- **WHEN** the wifi panel renders with N registration entries
- **THEN** the section shows the count N

### Requirement: Device tracking and new devices

On every successful poll the poller SHALL upsert every DHCP lease MAC into
`devices`: a new MAC is inserted with `first_seen` and `last_seen` set to
now; an existing MAC gets `last_seen` and (when the lease provides one) the
hostname refreshed — the `acknowledged` flag and `first_seen` are never
clobbered by an upsert. A device counts as NEW when it is unacknowledged and
its `first_seen` is within the last 7 days. The new-devices panel SHALL list
them (hostname, MAC, address, first seen relative to now, computed at
runtime) in a collapsible `<details>` element.

#### Scenario: first poll inserts devices

- **WHEN** the poller sees lease MACs the `devices` table does not know
- **THEN** each is inserted with `first_seen` and `last_seen` set and
  `acknowledged` false, and appears in the new-devices list

#### Scenario: acknowledge is never clobbered

- **WHEN** an acknowledged device's lease is upserted on a later poll
- **THEN** its `acknowledged` flag stays true and `first_seen` is unchanged

### Requirement: Acknowledge endpoint

`POST /api/devices/{mac}/ack` SHALL acknowledge one device: it SHALL be
wrapped in the existing `http.CrossOriginProtection` (cross-origin POST →
403), SHALL validate the MAC format (invalid → 400), SHALL answer an unknown
MAC with 404, and on success set the device's `acknowledged` flag and
redirect (PRG, 303) back to the index so the device leaves the new list —
a plain HTML form, no JavaScript.

#### Scenario: same-origin acknowledge

- **WHEN** a same-origin form POST acknowledges a known device
- **THEN** the response is a 303 redirect and the device no longer appears
  in the new-devices list

#### Scenario: cross-origin acknowledge is rejected

- **WHEN** a POST to the endpoint carries another site's `Origin`
- **THEN** the response is 403 and the device is unchanged

#### Scenario: unknown or malformed MAC

- **WHEN** the path MAC is not a valid MAC address format
- **THEN** the response is 400; when the format is valid but no such device
  exists, the response is 404

### Requirement: Router unreachable degrades the panels

While the router is unreachable the poller SHALL keep the last error in
memory and the four router panels SHALL show "router unreachable" with that
error, while the rest of the page (short links, bookmarks, checks,
electricity) keeps rendering with HTTP 200. A failed panel database query
SHALL degrade the router sections to an unavailable message, never fail the
page.

#### Scenario: unreachable router keeps the page alive

- **WHEN** the router cannot be reached and `GET /` is requested
- **THEN** the response is 200 and the router panels show "router
  unreachable" with the last error text

### Requirement: Four server-rendered panels

The index page SHALL render, server-side with html/template only and
precomputed display strings (the `checks`/`electricity` `PanelData` pattern):

- **Internet**: the current rx/tx rates in Mbit/s with one decimal, the
  public IP (CIDR prefix stripped) and a 24 h SVG area chart of the rx and tx
  rates from `wan_samples` (rx in cyan, tx in magenta per §8, applied through
  CSS classes because SVG `fill` cannot use `var()`), scaled to the maximum
  rate in the window with a floor so quiet data is not amplified. The chart
  geometry is numbers-only (the `web.SVGDoc` contract). With fewer than two
  sample rows in the window the chart is replaced by an empty-state message.
- **Wifi clients**: the joined table described in the wifi requirement.
- **Router health**: model (`board-name`), RouterOS `version`, uptime (the
  raw `1d7h44m20s`-style value formatted for humans), `cpu-load`, memory
  free/total (raw byte-count strings rendered human-readable) and the
  temperature when the health menu provides one (name varies — matched by
  containing "temperature"; absent → the row is omitted).
- **New devices**: the collapsible list described in the device-tracking
  requirement.

#### Scenario: panels render with fixture data

- **WHEN** the index page is rendered with a reachable poller
- **THEN** the Internet panel shows rates in Mbit/s and the public IP, the
  wifi table is sorted with a count, the health panel shows model, version,
  uptime, cpu-load and memory, and the new-devices list shows the fresh
  devices

#### Scenario: missing temperature omits the row

- **WHEN** the health list contains no entry whose name contains
  "temperature"
- **THEN** the health panel renders without a temperature row

#### Scenario: WAN chart with enough samples

- **WHEN** `wan_samples` holds at least two rows in the last 24 h and the
  index page is rendered
- **THEN** the Internet panel contains an SVG area chart with rx and tx area
  elements

#### Scenario: WAN chart without samples

- **WHEN** `wan_samples` holds fewer than two rows in the last 24 h
- **THEN** the Internet panel renders an empty-state message instead of a
  chart, and the page still returns 200
