# Spec Delta: dashboard-server

## MODIFIED Requirements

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

## ADDED Requirements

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