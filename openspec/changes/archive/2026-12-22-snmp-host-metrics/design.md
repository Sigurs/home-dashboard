# Design

## Context

See proposal.md for the motivation. What shapes the approach in today's code:

- Checks live in the `checks` table and are edited in the UI. A reconciler runs
  one goroutine per check; `runAndStore` performs the check, inserts one
  `check_results` row and logs one line. `sameDef` decides whether an edit
  restarts the goroutine.
- The panel reads each check's newest `check_results` row. Rows are removed
  after 7 days.
- Secrets come from environment variables, expanded into `config.yaml` at
  startup. The database and the UI hold none.
- The app has no login. Anyone on the LAN can add or edit a check.
- The hosts are Raspberry Pi, Unraid, MikroTik, Arch and Ubuntu machines. Only
  some of them should be polled.
- PLAN.md §3 lists the approved dependencies; additions need the owner's
  approval. The dashboard image must stay under 30 MiB.

## Goals / Non-Goals

**Goals:**

- Reuse the check's schedule, storage, retention, form and fragment refresh.
- Keep credentials out of anything a LAN visitor can read or redirect.

**Non-Goals:**

- A general SNMP monitor (custom OIDs, per-host credentials, traps, writes).

## Decisions

### 1. SNMP is a switch and a host on an existing check

`checks` gets `snmp_enabled bool NOT NULL DEFAULT false` and
`snmp_host text NOT NULL DEFAULT ''`. The owner wants to choose per host in the
UI, so the switch alone decides whether SNMP is used: existing and new checks
start off, and turning it off keeps the host for later. Turning it on without a
host is a validation error. The host is validated even while the switch is off,
so a stored value is always usable. The request is for metrics
"in addition to" uptime, and the row already has the name, group, order,
interval and private flag of the host. The SNMP host is entered separately
because the check's target may be a URL, or a name behind a reverse proxy that
is not the host itself.

*Alternative: a new check type `snmp`.* It would give each host two rows, and an
SNMP outage would show as a red host. It is the better choice only for devices
that answer nothing but SNMP; none were mentioned.

### 2. Metrics never touch the up/down state

`runAndStore` runs the check first, then, if `snmp_enabled` is set, reads the
metrics with a fresh context limited to the check's timeout, then inserts the
single row. The dot, latency and uptime come from the check alone. The read also
runs when the check failed, since that is when the load is most interesting.

A slow agent therefore delays the row by at most one timeout (5 s by default).
Running both in parallel would avoid that but adds coordination for little gain.

The read is wrapped in a `recover`. The library had bugs where one malformed
packet caused a panic (Decision 5), and in Go a panic in any goroutine ends the
whole program, unlike an exception in a Python thread.

### 3. SNMPv3 only, with one set of credentials in the config

```yaml
snmp:
  username: "${SNMP_USERNAME}"
  auth_protocol: "sha256"      # sha if one of the hosts lacks SHA-256
  auth_passphrase: "${SNMP_AUTH_PASSPHRASE}"
  priv_passphrase: "${SNMP_PRIV_PASSPHRASE}"
```

The security level is always authPriv, with AES-128 for encryption. The section
is passed to `checks.Start`; the values are never logged.

The deciding reason is that the app has no login. With v2c the community string
is the password and travels in clear text in every request, so any LAN visitor
could set a check's SNMP host to their own machine and receive it. SNMPv3 sends
only a keyed hash. An attacker who captures one can still guess passphrases
offline, so the README asks for long random ones, used only for this purpose.

One credential set covers all hosts. With mixed devices, `auth_protocol` must be
one they all support. The RouterOS manual for 7.26 lists SHA256 and AES for
SNMPv3; older references list only MD5 and SHA1, and the release that added
SHA256 was not found. net-snmp 5.9 on the Linux hosts and Unraid supports both.
So `sha256` stays the default, and the README says to use `sha` on every host
when a router offers nothing better.

Without credentials, an enabled check sends nothing and its line says that the
credentials are not configured.

*Alternative: v2c.* Simpler on the hosts, but it leaks the community as above.
Only worth adding if a host cannot do v3. *Alternative: credentials in the
database, per check.* More flexible, but puts secrets in clear text in the
database behind an app without login.

### 4. What is read

All OIDs are numeric; no MIB files are needed. Each run makes one Get for the
memory values and two bulk walks.

| Metric | Object | OID |
| --- | --- | --- |
| CPU | `hrProcessorLoad`, one per processor | `1.3.6.1.2.1.25.3.3.1.2` |
| Memory | `memTotalReal.0` | `1.3.6.1.4.1.2021.4.5.0` |
| Memory | `memAvailReal.0` (free, despite the name) | `1.3.6.1.4.1.2021.4.6.0` |
| Memory | `memBuffer.0` | `1.3.6.1.4.1.2021.4.14.0` |
| Memory | `memCached.0` | `1.3.6.1.4.1.2021.4.15.0` |
| Memory | `memSysAvail.0` (sent as a 64-bit counter) | `1.3.6.1.4.1.2021.4.27.0` |
| Disk, RAM fallback | `hrStorageTable` type, name, unit, size, used | `1.3.6.1.2.1.25.2.3.1.{2,3,4,5,6}` |

- **CPU** is the plain mean over processors. RFC 2790 defines the value as the
  average over the last minute, so polling more often than that shows no more
  detail. net-snmp reports no value until it has collected some history, so CPU
  can be "—" shortly after an agent starts.
- **Memory** uses the first of these that the host reports:
  1. `(total − memSysAvail) / total`. net-snmp fills `memSysAvail` from Linux
     `MemAvailable`; its MIB has the object from 5.9.1, and not in 5.9.0.
  2. `(total − free − buffers − cached) / total`, for older agents.
  3. The largest storage entry of type RAM (`…25.2.1.2`), for devices without
     the net-snmp objects. This is not used on Linux when 1 or 2 works, because
     net-snmp computes that entry as total minus free, so cache counts as used
     and a healthy server looks almost full.
- **Disks** are storage entries of type fixed disk (`…25.2.1.4`). net-snmp gives
  that type to every local filesystem it knows, including tmpfs, so
  mounts at or below `/dev`, `/run`, `/proc` and `/sys` are left out. Its source
  (5.9.4) skips types it does not know, among them squashfs (snap packages,
  always 100% full), overlay and `fuse.shfs`. Network disks have their own type
  and are left out.
- **One filesystem, several paths.** Bind mounts and btrfs subvolumes (common on
  Arch) appear once per path with identical numbers. Entries with the same unit,
  size and used count are listed once, under the shortest path.
- **"Fullest" on the owner's hosts.** RouterOS reports `main memory` as RAM,
  `system disk` as fixed disk and its tmpfs as virtual memory, so only the real
  disk counts (seen in recorded walks of real devices). Small boot partitions
  are included: a full one breaks updates. On Unraid the array disks, pools,
  `/boot` and the small `/var/log` are listed, but not `/mnt/user`, so an array
  disk that is filled on purpose will be the one shown. A mount that is not
  interesting is hidden on the host with net-snmp's `ignoreMount`; its entry
  then has size zero and is dropped.
- **Large volumes.** Size and used are signed 32-bit counts of allocation units,
  and a percentage needs only their ratio. Values are held as `int64`. net-snmp
  by default raises the unit until the size fits, so its ratio stays right. Some
  agents send the raw 32-bit pattern, which arrives negative; it is read as
  unsigned. With net-snmp's `realStorageUnits` option the high bits are cut off
  and the result can be wrong without any sign of it. The README says to leave
  that option off; entries with used above size are dropped.
- **Missing objects** give a "no such object" value for that item only, so the
  other metrics still work.

The arithmetic is a pure function from the received values to the metrics, so
all of these cases are table tests without a network.

### 5. Library: `github.com/gosnmp/gosnmp` v1.47.0 — approved

SNMPv3 involves key derivation, authentication and encryption, so writing it by
hand is not reasonable, and the standard library has no SNMP.

| Fact | Finding |
| --- | --- |
| Latest version | v1.47.0, released 2026-10-23 (Go module proxy) |
| Activity | repository updated in December 2026; at least five releases in 2026 |
| Maintainers | several long-term contributors |
| License | BSD-style, plus the Go authors' BSD license |
| Packages added to the binary | gosnmp only; its other requirements are for its tests |
| Known vulnerabilities in v1.47.0 | none found |

**v1.47.0 is the minimum version.** GitHub advisory GHSA-w96x-5v55-24xx, rated
critical (CVSS 9.1), affects v1.46.0 and older. It covers forged SNMPv3 answers
accepted by clients, which is this project's use, and crashes from malformed
packets. The advisory has no CVE number and OSV returned no entry for the
package, so **Trivy may not report an older version**. The minimum is therefore
recorded next to the dependency in PLAN.md §3.

v1.47.0 also has open issues planned for v1.48.0 about strict SNMPv3 checks. The
relevant one, #643, is that a client asking for encryption accepts an answer
that is authenticated but not encrypted. Forging one still requires the
authentication key. The issue about stale engine time (#647) is avoided by
opening a new session for each run.

*Alternative: run net-snmp's `snmpget` as a subprocess.* The runtime image is
distroless and has no such program, and passphrases would end up in process
arguments.

Session settings: UDP, one retry, attempt timeout of half the check's timeout,
and the overall limit from the context.

### 6. Metrics are stored in the check's result row

`check_results` gets nullable `cpu_pct`, `mem_pct` and `disk_pct` (integers), `disk_name`,
`disk_detail` and `metrics_error` (text). The insert and the "latest result"
query carry the new columns, and retention applies without a change.

`disk_detail` holds the list for the hover text, fullest first and shortest path
first on a tie, such as `/data 81%, / 43%`. The panel takes the displayed disk
name from a separate `disk_name` column, because names can contain commas and
spaces.

*Alternative: keep the latest values in memory, like the MikroTik poller.* No
result columns, but it needs shared state between scheduler and page, and values
vanish on restart. *Alternative: a separate metrics table.* A second table,
query and retention rule for data with the same key and lifetime.

### 7. Current values only, on a second line

Each value is shown as text on its own line in the check's row, because the
panel is a third of the page and the first line is already full. The rows keep 7
days of values, so sparklines could be added later without another migration.
They are left out because the request is to see utilization, and three more
charts per host would crowd the panel.

Interval and concurrency come from the check: 30 s by default, one goroutine per
check, at most one SNMP session per check at a time.

### 8. Test agent: a real `snmpd` container — base image approved

gosnmp has no agent, and a hand-written one would mean writing the SNMPv3
security layer a second time, with the risk of sharing the same mistakes. A
Dockerfile target `snmpd` installs Alpine's `net-snmp` on `alpine:3.25`, pinned
by digest, and upgrades the base's packages so that fixes newer than the pin are
included (Trivy found a HIGH one in busybox). It runs as a non-root user on port 1161, read-only, with a tmpfs for
its state directory and a committed config that holds dummy credentials, like
the other test doubles.

The integration test checks CPU, memory and a wrong passphrase. It does not
check exact disks, because what a container sees as mounted depends on the
machine; the table tests cover disks.

`config.compose.yaml` gets one new check with SNMP enabled, so existing local
databases pick it up as a new name.

*Alternative: a fake at the Go level only.* No new image, but nothing would test
SNMPv3 against a real implementation.

### 9. Licenses, docs and host setup

`tools/genlicenses` picks up gosnmp from the module graph, so `/about` needs no
code change. The README gains the setup for each kind of host. On Unraid SNMP
comes from the community `snmp` plugin. It keeps a custom `snmpd.conf` on the
flash drive and restores it at boot, but net-snmp's own state directory is in
RAM, so `createUser` must be in that file. The passphrases are therefore in
clear text on the flash drive and on the plugin's settings page. The plugin's
install script also tests itself with SNMP v2c and fails when that does not
answer, so the file keeps a v2c community limited to localhost. For Linux the
README must mention that Debian's
default `snmpd.conf` listens on localhost only and exposes only two small
subtrees. The three needed subtrees are `.1.3.6.1.2.1.25.2`,
`.1.3.6.1.2.1.25.3.3` and `.1.3.6.1.4.1.2021.4`, read-only, for an authPriv
user, with the firewall open to the dashboard only.

## Risks / Trade-offs

- [A LAN visitor can make the server send UDP packets to any host and port] →
  The same is already accepted for TCP and HTTP checks (OWASP: SSRF). Only read
  requests are sent, and the page shows percentages, disk names or an error, not
  raw answers. The remaining risk is probing which hosts run SNMP.
- [Captured SNMPv3 hashes can be attacked offline] → Long random passphrases and
  a read-only, restricted SNMP user.
- [SHA1 may be needed for an older router] → `sha256` is the default; the weaker choice
  must be made in the config.
- [gosnmp accepts authenticated but unencrypted answers until #643 is fixed] →
  Utilization percentages are not sensitive; upgrade when v1.48.0 is released.
- [A disk stuck on dead network storage can make an agent hang] → The timeout
  ends the read; only the metrics are affected.
- [Reading fails silently behind a firewall] → UDP gives no connection error, so
  the message is a timeout. The README lists what to check.
- [RouterOS and Unraid were checked against documentation, source code and
  recorded walks only] → The owner
  confirms on real devices after deployment.
- [`$` in a passphrase is changed by the config's variable syntax only if written
  in the file, but quotes and backslashes from the environment can break the
  YAML] → The README recommends letters and digits.

## Migration Plan

1. The owner approved the dependency and the test base image.
2. The migration only adds columns, so it runs at startup and keeps all data.
   SNMP is off on every existing check, so behaviour is unchanged.
3. To enable it: create the SNMPv3 user on each host, set the three environment
   variables, restart, and switch SNMP on for the chosen checks.
4. Rollback: run the previous image. It names its columns in every query, so the
   extra ones are ignored.
