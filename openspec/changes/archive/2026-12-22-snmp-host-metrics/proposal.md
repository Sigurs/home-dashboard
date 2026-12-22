# Proposal

## Why

The status checks only say whether a service answers. For some hosts the
owner also needs to see CPU, memory and disk utilization, so a host that is
up but running out of memory or disk is noticed before it fails.

## What Changes

- A status check gets an **SNMP metrics** switch, off by default, and an
  **SNMP host** field (`host` or `host:port`). While the switch is on, each run
  also reads CPU, memory and disk utilization from that host. While it is off,
  the check behaves as today and nothing is sent; the host stays saved so the
  switch can be turned on again.
- The check's row on the panel gets a second line, for example
  `CPU 12% · RAM 43% · Disk 81% /data`. The disk shown is the fullest one;
  hovering lists all of them.
- SNMP never changes a check's status dot, latency or uptime. When SNMP fails
  and the check succeeds, the check stays up and the second line says the
  metrics are unavailable and why.
- One set of **SNMPv3** credentials (authentication and encryption) comes from
  the config file's new `snmp` section, filled from environment variables.
  Credentials are never stored in the database or shown in the UI, and
  configuring them does not make the dashboard poll anything.
- A `snmpd` test container joins the local test stack, so the real protocol is
  tested without a real device.
- **New dependency, approved by the owner:** `github.com/gosnmp/gosnmp`
  v1.47.0.
- **New test-only base image, approved by the owner:** `alpine:3.25`,
  pinned by digest, with the `net-snmp` package.

Out of scope: SNMP v1/v2c, different credentials per host, history charts for
the metrics, alert thresholds or colours, network and temperature metrics,
SNMP traps, and SNMP writes.

## Capabilities

### New Capabilities

- `host-metrics`: reading CPU, memory and disk utilization from chosen hosts
  over SNMP and showing them next to the host's status check.

### Modified Capabilities

- `status-checks`: the stored result row also carries the metrics, the add and
  edit forms gain the SNMP switch and host, and both are validated.
- `config`: a new optional `snmp` section, and its passphrases join the list of
  secrets that come only from the environment.
- `data-store`: a migration adds the SNMP switch, host and metric columns.
- `build-pipeline`: the SNMP test agent joins the test stack and the image scan.

## Impact

- Code: `internal/checks` (new `snmp.go`, scheduler, panel, form handlers),
  `internal/store/checks.go`, `internal/config`, `cmd/dashboard/main.go`,
  `web/templates/checks.html`, `web/static/app.css`.
- Database: `migrations/005_check_metrics.sql`, additive columns only.
- Build and test: `go.mod`, `go.sum`, `Dockerfile`, `compose.yaml`,
  `compose.deploy.yaml`, `build.sh`, the three config files.
- Docs: `README.md`, `NOTES.md`, and the approved dependency table in `PLAN.md`.
- Network: the dashboard sends UDP to port 161 of the chosen hosts. No new
  listening port.
- No overlap with the in-progress changes: `add-todos` and
  `publish-arm64-image` modify other requirements, and migration 005 is free.
