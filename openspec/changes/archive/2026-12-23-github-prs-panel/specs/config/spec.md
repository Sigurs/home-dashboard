# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
