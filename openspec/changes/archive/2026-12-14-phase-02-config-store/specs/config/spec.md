# Spec Delta: config

## Purpose

The configuration file the dashboard starts from: its keys and defaults,
`${VAR}` environment expansion for secrets, and the startup validation rules
that reject a bad config with a clear message (PLAN.md §6, §9).

## ADDED Requirements

### Requirement: Config file loading and defaults

The server SHALL load its configuration from a YAML file given by the
`-config` flag (default `/config.yaml`). Every key except `database_url`
SHALL have a default: `listen` `:8080`, `timezone` `Europe/Helsinki`, and the
`mikrotik`, `electricity` and `checks` defaults listed in PLAN.md §9 (§6).

#### Scenario: minimal config gets defaults

- **WHEN** a config file sets only `database_url`
- **THEN** loading succeeds and every other key holds its documented default

#### Scenario: missing config file

- **WHEN** the `-config` path does not exist
- **THEN** startup fails with an error that names the path

### Requirement: Environment expansion

The server SHALL expand `${VAR}` references in the raw config text against
the process environment before parsing. Secrets (`DATABASE_URL`,
`MIKROTIK_PASSWORD`) SHALL come only from environment variables, never from
committed files.

#### Scenario: secret expanded from the environment

- **WHEN** the config contains `database_url: "${DATABASE_URL}"` and the
  environment sets `DATABASE_URL`
- **THEN** the loaded config's `database_url` equals the environment value

#### Scenario: unset variable expands to empty

- **WHEN** the config references a variable that the environment does not set
- **THEN** the reference expands to an empty string (and a required value
  like `database_url` then fails validation)

### Requirement: Startup validation

The server SHALL fail at startup with a clear message naming the offending
key or check when the config contains: an unknown check type, a duplicate
check name, a bad duration, `cheap_below >= expensive_above`, or an empty
`database_url`.

#### Scenario: unknown check type

- **WHEN** a check has `type: icmp`
- **THEN** loading fails with a message naming the check name and the
  unknown type

#### Scenario: duplicate check name

- **WHEN** two checks share the same name
- **THEN** loading fails with a message naming the duplicated name

#### Scenario: bad duration

- **WHEN** a duration field (for example `mikrotik.poll_interval` or a
  check's `interval`) holds a value that is not a valid duration
- **THEN** loading fails with a message naming the field and the value

#### Scenario: overlapping price thresholds

- **WHEN** `electricity.cheap_below` is greater than or equal to
  `electricity.expensive_above`
- **THEN** loading fails with a message naming both values

### Requirement: Example config and env placeholder files

The repository SHALL ship `config.example.yaml` containing exactly the
example from PLAN.md §9, and `.env.example` listing the secret variable
names (`DATABASE_URL`, `MIKROTIK_PASSWORD`) as placeholders with no values.

#### Scenario: example config parses

- **WHEN** `config.example.yaml` is loaded with both environment variables
  set
- **THEN** loading succeeds with no validation errors