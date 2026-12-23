# config Specification

## Purpose
The configuration file the dashboard starts from: its keys and defaults,
`${VAR}` environment expansion for secrets, and the startup validation rules
that reject a bad config with a clear message (PLAN.md §6, §9).

## Requirements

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
`MIKROTIK_PASSWORD`, `SNMP_AUTH_PASSPHRASE`, `SNMP_PRIV_PASSPHRASE`, `GITHUB_TOKEN`)
SHALL come only from environment variables, never from committed files.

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

The repository SHALL ship `config.example.yaml` containing the example from
PLAN.md §9 plus three owner-approved optional additions,
`websearch_url: "${SEARXNG_URL}"`, the `snmp` section and the `github` section (deliberate deviations from "exactly the
§9 example", recorded in NOTES.md), and `.env.example` listing the secret
variable names (`DATABASE_URL`, `MIKROTIK_PASSWORD`, `SNMP_AUTH_PASSPHRASE`,
`SNMP_PRIV_PASSPHRASE`, `GITHUB_TOKEN`) as placeholders with no
values (`SEARXNG_URL` and `SNMP_USERNAME` are not secrets, so they are not listed
there).

#### Scenario: example config parses

- **WHEN** `config.example.yaml` is loaded with `DATABASE_URL` and
  `MIKROTIK_PASSWORD` set
- **THEN** loading succeeds with no validation errors
- **AND** with `SEARXNG_URL` unset the example's `websearch_url` expands to
  the empty string, which is valid
- **AND** with the SNMP variables unset, SNMP counts as not configured
- **AND** with `GITHUB_TOKEN` unset, GitHub counts as not configured

### Requirement: Optional web-search URL

The server SHALL accept an optional top-level `websearch_url` key — the base
URL of the owner's SearXNG instance used by the search box's web-search
fallback. The key has no default; empty or unset is valid and means "no web
search". The value comes from trusted config only: there is no runtime UI
to set it.

#### Scenario: configured URL is loaded

- **WHEN** the config sets `websearch_url: "https://searx.example.com"`
- **THEN** loading succeeds and the config holds that URL

#### Scenario: unset means no web search

- **WHEN** the config omits `websearch_url`, or the key expands to an empty
  string
- **THEN** loading succeeds and the value is the empty string

#### Scenario: environment expansion works end to end

- **WHEN** the config contains `websearch_url: "${SEARXNG_URL}"` and the
  environment sets `SEARXNG_URL`
- **THEN** the loaded config's `websearch_url` equals the environment value
- **AND** when `SEARXNG_URL` is unset the reference expands to an empty
  string, which is valid (no web search)

### Requirement: Web-search URL validation

A non-empty `websearch_url` SHALL parse as an absolute `http` or `https` URL
with a host. Any other value (for example a `javascript:` URL or a typo)
SHALL fail startup with a clear message naming the key and the value, so a
config typo can never become a script URL in the page.

#### Scenario: non-http scheme is rejected

- **WHEN** `websearch_url` holds a value that is not an absolute http/https
  URL (for example `javascript:alert(1)`)
- **THEN** loading fails with a message naming `websearch_url` and the value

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

### Requirement: GitHub settings

The server SHALL accept an optional `github` section with `token`, `accounts` (a list of GitHub user or
organization names, at most 10), `api_url` (default `https://api.github.com`) and `poll_interval`
(default `2m`). A missing section, token or account list SHALL be valid and mean that GitHub is not
configured.

#### Scenario: not configured

- **WHEN** the `github` section is missing, or `GITHUB_TOKEN` is unset
- **THEN** loading succeeds

#### Scenario: defaults

- **WHEN** the section sets only `token` and `accounts`
- **THEN** the API address is `https://api.github.com` and the poll interval 2 minutes

### Requirement: GitHub settings validation

Startup SHALL fail with a message naming the key when an account is not a valid GitHub name, more than
10 accounts are given, `api_url` is not an absolute `http` or `https` URL, or `poll_interval` is not a
duration greater than 0. The message SHALL NOT contain the token.

#### Scenario: account with search syntax

- **WHEN** `accounts` contains `Sigurs is:closed`
- **THEN** loading fails with a message naming `github.accounts` and the value

#### Scenario: zero poll interval

- **WHEN** `github.poll_interval` is `0s`
- **THEN** loading fails with a message naming `github.poll_interval` and `0s`
