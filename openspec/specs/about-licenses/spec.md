# about-licenses Specification

## Purpose
TBD - created by archiving change phase-08-about. Update Purpose after archive.

## Requirements

### Requirement: About page

The server SHALL serve `GET /about` as a read-only HTML page (HTTP 200)
showing the app name and its version: the version injected at build time via
`-ldflags -X` from the `VERSION` file (§9), or `dev` when the binary was
built without the injection (plain `go run`/`go test`). The page SHALL list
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
  with (the injected `VERSION` value in a release build; `dev` without
  ldflags injection)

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

### Requirement: License generation

`go generate ./...` SHALL run `tools/genlicenses`, which writes
`internal/about/licenses.json` — a gitignored, generated file (§4) — listing:

1. every module whose packages are linked into `./cmd/dashboard`, per
   `go list -deps -f '{{with .Module}}…{{end}}' ./cmd/dashboard` (§9):
   module path, version, the license name taken from the first lines of the
   module's LICENSE file, and the full license text. The license file is
   found by globbing the module directory for `LICENSE*` (recorded); a
   module without one (the main module) is recorded as having no license
   file.
2. a Go standard library entry (name, toolchain version, BSD-3-Clause text
   from the toolchain's own LICENSE file).
3. every `web/static/vendor/*/LICENSE` file (SortableJS 1.15.7 — recorded
   name/version map).

The tool SHALL be stdlib-only, SHALL NOT access the network beyond what the
Go toolchain itself needs from the module cache, and SHALL produce
deterministic output (modules sorted by path; stable JSON).

#### Scenario: generated list covers the binary

- **WHEN** `tools/genlicenses` runs against `./cmd/dashboard`
- **THEN** the output contains an entry for `github.com/jackc/pgx/v5` with
  its MIT license text, one for the Go standard library, and one for
  `SortableJS`
- **AND** every entry carries a non-empty license text except modules
  without a LICENSE file

#### Scenario: output is deterministic

- **WHEN** the generator runs twice against the same tree
- **THEN** the two `licenses.json` outputs are byte-identical
