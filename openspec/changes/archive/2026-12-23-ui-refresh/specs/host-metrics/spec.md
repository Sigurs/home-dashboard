# Spec Delta

## MODIFIED Requirements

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
