# Spec Delta

## ADDED Requirements

### Requirement: SNMP credentials

The server SHALL accept an optional `snmp` section with `username`,
`auth_passphrase`, `priv_passphrase` and `auth_protocol` (`sha256`, the default,
or `sha`). All three credentials empty means SNMP is not configured, which is
valid. Startup SHALL fail when only some of them are set, when a passphrase is
shorter than 8 characters or when the protocol is unknown. The error SHALL name
the key and SHALL NOT contain a passphrase.

#### Scenario: not configured

- **WHEN** the `snmp` section is missing, or its variables expand to empty
- **THEN** loading succeeds and SNMP counts as not configured

#### Scenario: incomplete credentials

- **WHEN** the username and authentication passphrase are set and
  `priv_passphrase` is empty
- **THEN** loading fails with a message naming `snmp.priv_passphrase`

#### Scenario: short passphrase

- **WHEN** a passphrase has 7 characters
- **THEN** loading fails with a message naming the key and not the value

### Requirement: SNMP settings in seeded checks

A `checks` entry in the config file SHALL accept an optional `snmp_enabled`
(default `false`) and `snmp_host`, which are stored when the entry is first
seeded. An invalid host, or `snmp_enabled` without a host, SHALL fail startup
with a message naming the check.

#### Scenario: seeded with an SNMP host

- **WHEN** a new check in the config file sets `snmp_host: "nas.lan"` and not
  `snmp_enabled`
- **THEN** the stored check has that SNMP host and SNMP is off

#### Scenario: invalid SNMP host

- **WHEN** a check in the config file sets `snmp_host: "http://nas.lan"`
- **THEN** loading fails with a message naming the check

## MODIFIED Requirements

### Requirement: Environment expansion

The server SHALL expand `${VAR}` references in the raw config text against
the process environment before parsing. Secrets (`DATABASE_URL`,
`MIKROTIK_PASSWORD`, `SNMP_AUTH_PASSPHRASE`, `SNMP_PRIV_PASSPHRASE`) SHALL come
only from environment variables, never from committed files.

#### Scenario: secret expanded from the environment

- **WHEN** the config contains `database_url: "${DATABASE_URL}"` and the
  environment sets `DATABASE_URL`
- **THEN** the loaded config's `database_url` equals the environment value

#### Scenario: unset variable expands to empty

- **WHEN** the config references a variable that the environment does not set
- **THEN** the reference expands to an empty string (and a required value
  like `database_url` then fails validation)

### Requirement: Example config and env placeholder files

The repository SHALL ship `config.example.yaml` containing the example from
PLAN.md §9 plus two owner-approved optional additions,
`websearch_url: "${SEARXNG_URL}"` and the `snmp` section (deliberate deviations from "exactly the
§9 example", recorded in NOTES.md), and `.env.example` listing the secret
variable names (`DATABASE_URL`, `MIKROTIK_PASSWORD`, `SNMP_AUTH_PASSPHRASE`,
`SNMP_PRIV_PASSPHRASE`) as placeholders with no
values (`SEARXNG_URL` and `SNMP_USERNAME` are not secrets, so they are not listed
there).

#### Scenario: example config parses

- **WHEN** `config.example.yaml` is loaded with `DATABASE_URL` and
  `MIKROTIK_PASSWORD` set
- **THEN** loading succeeds with no validation errors
- **AND** with `SEARXNG_URL` unset the example's `websearch_url` expands to
  the empty string, which is valid
- **AND** with the SNMP variables unset, SNMP counts as not configured
