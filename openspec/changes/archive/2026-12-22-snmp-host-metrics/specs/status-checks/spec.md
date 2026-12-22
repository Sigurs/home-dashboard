# Spec Delta

## MODIFIED Requirements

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
