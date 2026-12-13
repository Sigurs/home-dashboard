# dashboard-server Specification

## Purpose
The HTTP surface of the home dashboard: a health endpoint used by the compose
setup and a minimal index page that already carries the Tokyo Night theme all
later panels build on.

## Requirements

### Requirement: Health endpoint

The server SHALL serve `GET /healthz` and return HTTP 200 with an empty body
only when a database ping succeeds; otherwise it SHALL return HTTP 503. (The
phase-1 static 200 is replaced by the database-ping gate from PLAN.md §6.)

#### Scenario: health check succeeds

- **WHEN** a client sends `GET /healthz` and the database ping succeeds
- **THEN** the response status is 200

#### Scenario: database unreachable

- **WHEN** a client sends `GET /healthz` and the database ping fails
- **THEN** the response status is 503

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200. In
phase 1 the page is an empty placeholder (no panels yet).

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet

### Requirement: Tokyo Night theme

The index page SHALL be styled with the Tokyo Night palette from PLAN.md §8,
defined as CSS custom properties on the root element, using exactly those
colours (`--bg`, `--bg-dark`, `--bg-hl`, `--border`, `--fg`, `--fg-dim`,
`--comment`, `--blue`, `--cyan`, `--green`, `--yellow`, `--orange`, `--red`,
`--magenta`, `--teal`) and no other colour literals in the stylesheet.

#### Scenario: theme colours are custom properties

- **WHEN** the stylesheet `web/static/app.css` is served at `GET /static/app.css`
- **THEN** the response contains a `:root` block defining all fifteen Tokyo
  Night custom properties
- **AND** the stylesheet contains no colour literals outside that block

### Requirement: Request logging

The server SHALL emit one structured JSON log line per HTTP request (PLAN.md
§6 cross-cutting) containing at least the method, path, response status and
handling duration.

#### Scenario: a request is logged

- **WHEN** a client sends `GET /healthz`
- **THEN** exactly one JSON log line is written with the method `GET`, the
  path `/healthz`, status 200 and a duration

### Requirement: healthcheck subcommand

The dashboard binary SHALL provide a `healthcheck` subcommand (the distroless
runtime image has no curl) that exits 0 when the database ping succeeds and
non-zero otherwise, using the same configuration as the server.

#### Scenario: subcommand reports database health

- **WHEN** `/dashboard healthcheck` runs against a reachable database
- **THEN** the exit code is 0
- **AND** when the database is unreachable the exit code is non-zero
