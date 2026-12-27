# Spec Delta

## MODIFIED Requirements

### Requirement: About page

The server SHALL serve `GET /about` as a read-only HTML page (HTTP 200)
showing the app name and its version: the version injected at build time via
`-ldflags -X` (§9), or `dev` when no version was given to the build (a local
image, plain `go run`/`go test`). The page SHALL list
every license from the embedded `licenses.json`, one `<details>/<summary>`
entry per license so that clicking an entry expands its full text with **no
JavaScript** (matching §7's no-JS ethos and keeping app.js within budget);
module names, versions, license names and license text SHALL pass through
html/template escaping. The page SHALL NOT require the database: it renders
even when no database is reachable. When `licenses.json` is missing, empty
or malformed, the page SHALL still render with HTTP 200, showing the version
and a "licenses unavailable" message instead of failing.

#### Scenario: about page is served

- **WHEN** a client sends `GET /about` to a running server
- **THEN** the response status is 200
- **AND** the body shows the app name and the version the binary was built
  with (for example `2026.12.28-0a1b2c3-57` in a published image; `dev` in a
  local build)

#### Scenario: license entries expand without JavaScript

- **WHEN** the about page is rendered with licenses present
- **THEN** every license is a `<details>` element whose `<summary>` names
  the module (with its version when known) and license name, and whose
  body holds the full license text
- **AND** expanding or collapsing works through the HTML element alone

#### Scenario: the page lists the binary's modules (§11 row 8)

- **WHEN** the about page is rendered from a build whose `licenses.json`
  was generated from `./cmd/dashboard`
- **THEN** the list contains `github.com/jackc/pgx/v5` (§10 smoke check 5)
  and the vendored `SortableJS` entry

#### Scenario: licenses unavailable

- **WHEN** the embedded `licenses.json` is missing, empty or unparseable
- **THEN** `GET /about` still returns 200 with the version and a "licenses
  unavailable" message
