# host-metrics Specification

## Purpose
Shows CPU, memory and disk utilization, read over SNMP, for the hosts the owner
chooses, next to the status check that watches the same host.

## Requirements

### Requirement: Metrics are opt-in per check

A status check SHALL have an SNMP switch, off by default, and an SNMP host,
given as `host` or `host:port` with port 161 as the default. The server SHALL
send SNMP requests only for checks whose switch is on, and only read requests.
Configured credentials or a stored SNMP host alone SHALL NOT cause any SNMP
request. Turning the switch off SHALL keep the stored host.

#### Scenario: off by default

- **WHEN** credentials are configured and a check is created without touching
  the SNMP switch, or existed before this feature
- **THEN** SNMP is off for it and no SNMP request is sent

#### Scenario: switched off with a stored host

- **WHEN** a check with a stored SNMP host and the switch off runs
- **THEN** no SNMP request is sent, and its row shows neither metrics nor an
  "unavailable" message, even if older results hold metrics

#### Scenario: switched off and on again

- **WHEN** the owner turns the switch off, saves, and later turns it on
- **THEN** the SNMP host is still filled in and is used again

#### Scenario: check with SNMP on

- **WHEN** a check with SNMP on runs and the agent answers
- **THEN** the CPU, memory and disk utilization are stored with that run's
  result

#### Scenario: SNMP settings are changed in the UI

- **WHEN** the owner changes a check's SNMP switch or host
- **THEN** the next run uses the new values without a server restart

### Requirement: Metrics do not affect check status

The result of the SNMP read SHALL NOT change the check's status, latency or
uptime. The SNMP read SHALL be attempted whether the check itself succeeded or
failed, and SHALL be bounded by its own limit equal to the check's timeout.

#### Scenario: SNMP fails while the check succeeds

- **WHEN** the check succeeds and the SNMP agent does not answer
- **THEN** the check is recorded as up with its normal latency
- **AND** the failure reason is stored with the result

#### Scenario: check fails while SNMP works

- **WHEN** the check fails and the SNMP agent answers
- **THEN** the check is recorded as down and the metrics are still stored

#### Scenario: malformed answer

- **WHEN** the SNMP read fails unexpectedly on a malformed answer
- **THEN** the failure is recorded for that check and the server keeps running

### Requirement: CPU utilization

CPU utilization SHALL be the average of the load percentages the host reports
for all of its processors, rounded to a whole percent.

#### Scenario: several processors

- **WHEN** a host reports processor loads of 10, 20, 30 and 40
- **THEN** its CPU utilization is 25%

### Requirement: Memory utilization

Memory utilization SHALL NOT count memory used for buffers and cache as used
when the host reports enough to tell. It SHALL use the host's own estimate of
available memory when reported; otherwise free, buffer and cache memory count
as available. A host that reports none of these SHALL fall back to its generic
RAM storage entry.

#### Scenario: available memory is reported

- **WHEN** a host reports 1000 kB total and 600 kB available memory
- **THEN** its memory utilization is 40%

#### Scenario: older Linux agent

- **WHEN** a host reports 1000 kB total, 100 kB free, 50 kB buffers and 350 kB
  cached, and no available-memory value
- **THEN** its memory utilization is 50%

#### Scenario: only generic storage entries

- **WHEN** a host reports only a RAM storage entry of size 1000 with 700 used
- **THEN** its memory utilization is 70%

### Requirement: Disk utilization

Disk utilization SHALL be reported for each fixed disk the host lists, as used
space divided by size. Network disks, removable disks, entries of size zero and
mounts under `/dev`, `/run`, `/proc` and `/sys` SHALL be left out. Sizes SHALL
be computed without 32-bit overflow, and an entry whose numbers cannot be valid
SHALL be left out rather than shown wrong. A filesystem that the host lists
under several paths with identical numbers SHALL be listed once, under the
shortest path.

#### Scenario: fullest disk

- **WHEN** a host reports `/` at 43% and `/data` at 81%
- **THEN** the disk utilization is 81% for `/data`, and both are listed in the
  details

#### Scenario: equally full mounts

- **WHEN** two mounts have the same utilization
- **THEN** the one with the shorter path is shown

#### Scenario: same filesystem mounted twice

- **WHEN** a host reports `/` and `/home` with the same unit, size and used space
- **THEN** only `/` is listed

#### Scenario: size sent as a negative number

- **WHEN** an agent reports a volume's size as a negative 32-bit number because
  it exceeds the signed range
- **THEN** the value is read as the unsigned number it represents

#### Scenario: impossible values

- **WHEN** an entry reports more used space than its size
- **THEN** that entry is left out

### Requirement: Partial metrics

A metric the host does not report SHALL be shown as "—" while the others are
shown normally. A read that yields none of the three SHALL count as failed.

#### Scenario: host without processor data

- **WHEN** a host reports memory and disks but no processor load
- **THEN** CPU shows "—" and memory and disk show their values

#### Scenario: host that allows access to none of the data

- **WHEN** a host answers but reports none of the three metrics
- **THEN** the result carries a failure reason saying no metrics were returned

### Requirement: Metrics line on the panel

A check with SNMP on SHALL show the CPU, memory and disk percentages from its
latest result, each with a label, the number and a meter, with the name of the
fullest disk, and all disks on hover. A meter SHALL change colour from 75% and
again from 90%. When the latest read failed, the row SHALL say the metrics are
unavailable and give the reason, and SHALL NOT show older values as
current. Text from the host SHALL be escaped.

#### Scenario: metrics shown

- **WHEN** the latest result holds CPU 12, memory 43 and disk 81 on `/data`
- **THEN** the check's row shows CPU 12%, RAM 43% and Disk `/data` 81%, each with
  a meter of that value
- **AND** only the disk meter has the first warning colour

#### Scenario: metric not reported

- **WHEN** the latest result has no CPU value
- **THEN** CPU shows "—" without a meter, and the other two show theirs

#### Scenario: latest read failed

- **WHEN** the latest SNMP read failed and an earlier one succeeded
- **THEN** the row says the metrics are unavailable and gives the reason

#### Scenario: markup in a disk name

- **WHEN** a host reports a disk name containing HTML
- **THEN** the page shows it as text

### Requirement: Authenticated and encrypted SNMP

The server SHALL use SNMPv3 with both authentication and encryption, and SHALL
NOT fall back to an unauthenticated or unencrypted SNMP version. Passphrases
SHALL NOT appear in the database, in any page or in the logs.

#### Scenario: wrong passphrase

- **WHEN** the configured passphrase does not match the host's
- **THEN** the read fails, and neither the stored reason nor the log contains a
  passphrase

#### Scenario: credentials are not configured

- **WHEN** a check has SNMP on and the config has no SNMP credentials
- **THEN** no SNMP request is sent and the check's row says the credentials are
  not configured
