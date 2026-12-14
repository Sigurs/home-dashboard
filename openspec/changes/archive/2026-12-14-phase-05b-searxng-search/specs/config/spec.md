# Spec Delta: config

## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Example config and env placeholder files

The repository SHALL ship `config.example.yaml` containing the example from
PLAN.md §9 plus one owner-approved optional line,
`websearch_url: "${SEARXNG_URL}"` (a deliberate deviation from "exactly the
§9 example", recorded in NOTES.md), and `.env.example` listing the secret
variable names (`DATABASE_URL`, `MIKROTIK_PASSWORD`) as placeholders with no
values (`SEARXNG_URL` is not a secret, so it is not listed there).

#### Scenario: example config parses

- **WHEN** `config.example.yaml` is loaded with both environment variables
  set
- **THEN** loading succeeds with no validation errors
- **AND** with `SEARXNG_URL` unset the example's `websearch_url` expands to
  the empty string, which is valid