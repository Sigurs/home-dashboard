# Spec Delta

## ADDED Requirements

### Requirement: SNMP test agent

`compose.yaml` SHALL define an `snmpd` service that runs a real SNMP agent with
dummy SNMPv3 credentials, for the test profile and the local stack. It SHALL be
built from a base image pinned by digest, publish no host port, and be hardened
like the other services. It SHALL NOT be part of the dashboard image or of
`compose.deploy.yaml`.

#### Scenario: tests read from a real agent

- **WHEN** `./build.sh test` runs
- **THEN** the integration test reads CPU and memory utilization from the
  `snmpd` service over authenticated and encrypted SNMPv3

#### Scenario: local stack shows metrics

- **WHEN** `./build.sh up` runs and the example check has run once
- **THEN** the status checks panel shows its metrics line

### Requirement: SNMP test agent image is scanned

`./build.sh image` SHALL build the SNMP test agent image and `./build.sh scan`
SHALL scan it the same way as the other built images.

#### Scenario: scan covers the agent image

- **WHEN** `./build.sh scan` runs
- **THEN** the agent image is scanned, and a CRITICAL or HIGH finding without a
  documented exception fails the command
