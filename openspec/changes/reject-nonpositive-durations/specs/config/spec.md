# Spec Delta

## ADDED Requirements

### Requirement: Scheduling durations are positive

The server SHALL fail at startup when `mikrotik.poll_interval` or a check's `interval` or `timeout`
in the config file is zero or negative. The message SHALL name the field, the value and, for a
check, the check's name.

#### Scenario: check with a zero interval

- **WHEN** a check in the config file has `interval: "0s"`
- **THEN** loading fails with a message naming the check, `interval` and `0s`, and nothing is seeded

#### Scenario: check with a negative timeout

- **WHEN** a check in the config file has `timeout: "-1s"`
- **THEN** loading fails with a message naming the check, `timeout` and `-1s`

#### Scenario: zero poll interval

- **WHEN** the config file has `poll_interval: "0s"` under `mikrotik`
- **THEN** loading fails with a message naming `mikrotik.poll_interval` and `0s`
