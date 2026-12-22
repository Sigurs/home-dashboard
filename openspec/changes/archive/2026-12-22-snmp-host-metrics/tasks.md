# Tasks

## 1. Approvals and dependency

- [x] 1.1 Get the owner's approval for `github.com/gosnmp/gosnmp` v1.47.0 and for the `alpine:3.25` test base image; verify both answers are recorded in `NOTES.md` before anything is added
- [x] 1.2 Check for a gosnmp release or advisory newer than v1.47.0 and stop to ask if there is one; verify the result is recorded in `NOTES.md`
- [x] 1.3 Add gosnmp to the PLAN.md §3 table with the note "v1.47.0 or newer, GHSA-w96x-5v55-24xx"; verify by reading the table

## 2. Database and store

- [x] 2.1 Add `migrations/005_check_metrics.sql` with `checks.snmp_enabled` (default false), `checks.snmp_host` and the nullable `check_results` columns from design Decision 6 (`cpu_pct`, `mem_pct`, `disk_pct`, `disk_name`, `disk_detail`, `metrics_error`), and update the schema version the store tests expect; verify with a test that upgrades a version 4 database holding a check and a result and finds both unchanged with SNMP off
- [x] 2.2 Carry `snmp_enabled` and `snmp_host` through the check list, create, update and seed queries; verify the store tests cover a round trip for each, a new check being off by default, and off then on keeping the host
- [x] 2.3 Validate the SNMP host in the store as the `status-checks` delta describes; verify table tests accept empty, `nas.lan`, `nas.lan:1161`, `192.168.1.5` and `[fd00::1]:161`, and reject `http://nas.lan/`, `nas.lan:99999` and `nas.lan/x`, and an empty host while SNMP is on
- [x] 2.4 Carry the metric columns through the result insert and the latest-result query; verify a test stores and reads a row with all metrics, one with an error, and one without metrics

## 3. Configuration

- [x] 3.1 Add the `snmp` section with its validation, and `snmp_enabled` and `snmp_host` on `checks` entries; verify table tests cover every scenario of the `config` delta and assert that no error text contains the passphrase
- [x] 3.2 Add the `snmp` section to `config.example.yaml` and `config.deploy.yaml`, and pass the three variables through in `compose.deploy.yaml`; verify the example-config test passes with the SNMP variables unset
- [ ] 3.3 Give the owner a command that adds the empty names `SNMP_AUTH_PASSPHRASE` and `SNMP_PRIV_PASSPHRASE` to `.env.example`, because the agent must not read `.env*` files; verify by the owner's confirmation
- [x] 3.4 Document the new keys in the README configuration tables and the variables in its setup section; verify each key in `internal/config` appears there

## 4. SNMP reader

- [x] 4.1 Write the pure calculation from received values to metrics in `internal/checks/snmp.go`; verify table tests cover each CPU, memory, disk and partial-metrics scenario of the `host-metrics` spec
- [x] 4.2 Add gosnmp with `./build.sh tidy` when its first import exists; verify `go.mod` gains gosnmp v1.47.0 as the only new direct requirement and list any new indirect ones for the owner
- [x] 4.3 Write the SNMPv3 read (authPriv, new session per run, context limit, `recover`, no library logger); verify a test against a local UDP socket that never answers ends within the timeout, and a test shows that a panic becomes an error

## 5. Test agent

- [x] 5.1 Add the `snmpd` target to the `Dockerfile` on the digest-pinned `alpine:3.25`, with a config holding dummy SNMPv3 credentials and the three subtrees; verify the container starts as a non-root user with a read-only filesystem and also with a random UID
- [x] 5.2 Add the `snmpd` service to `compose.yaml` for the test profile and the local stack, hardened and without a host port; verify `podman-compose config` shows it and `compose.deploy.yaml` does not contain it
- [x] 5.3 Add an integration test that reads CPU and memory from the `snmpd` service and fails cleanly with a wrong passphrase; verify it passes in `./build.sh test` and is skipped when the agent's address is not set
- [x] 5.4 Build the agent image in `./build.sh image` and scan it in `./build.sh scan`; verify the scan output lists it, and report any CRITICAL or HIGH finding with CVE, package, installed and fixed version

## 6. Scheduler and panel

- [x] 6.1 Read the metrics in `runAndStore` after the check, add the outcome to the same log line (follow the `logging-best-practices` skill), and compare both SNMP fields in `sameDef`; verify tests show one row per run, unchanged status and uptime when SNMP fails, metrics stored when the check fails, a restart after either field is edited, and no packet arriving at a local UDP socket while SNMP is off although credentials and a host are set
- [x] 6.2 Pass the credentials from the config to `checks.Start`; verify a check with SNMP on and no credentials stores "not configured" without sending a packet
- [x] 6.3 Show the metrics line in `web/templates/checks.html` and style it in `app.css` with the existing colour variables; verify render tests cover values, a missing metric, a failed read, missing credentials, SNMP off with older metrics stored, and a disk name containing HTML
- [x] 6.4 Add the "SNMP metrics" checkbox and the SNMP host field to the add and edit forms and the form handler; verify handler tests cover default off, saving, switching off and on again with the host kept, pre-filling, a rejected value and on without a host
- [x] 6.5 Add the example check with SNMP on to `config.compose.yaml`; verify `./build.sh up` shows its metrics line, look at the panel in edit and normal mode at full and narrow width, then run `./build.sh down`

## 7. Host setup documentation

- [x] 7.1 Write the README section on enabling SNMPv3 on Raspberry Pi OS and Ubuntu, Arch, Unraid and MikroTik (user, three subtrees, listen address, firewall, leave `realStorageUnits` at its default, one auth protocol on all hosts), with passphrase advice and a list of what to check on a timeout; verify the Linux commands work against a throwaway `snmpd` container and mark the MikroTik and Unraid parts as not tested on a device

## 8. Integration checks

- [x] 8.1 Run `./build.sh all` (lint, race tests, images, Trivy scan, smoke); verify it exits 0 and the dashboard image is under 30 MiB
- [x] 8.2 Verify `/about` lists `github.com/gosnmp/gosnmp` v1.47.0 with its license text
- [x] 8.3 Search the test run's logs, the rendered page and a dump of the test database for the dummy passphrases; verify there are no matches
- [x] 8.4 Record the decisions and the open risks in `NOTES.md`, and run `openspec validate snmp-host-metrics --strict`; verify it reports the change as valid

## Workflow follow-up

- After deployment the owner compares the values with `top`, `free` and `df` on one real host of each kind.
- Archive the change after review and sync the deltas into the main specs.
