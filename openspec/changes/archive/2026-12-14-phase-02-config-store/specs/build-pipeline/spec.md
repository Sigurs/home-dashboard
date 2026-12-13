# Spec Delta: build-pipeline

## MODIFIED Requirements

### Requirement: Race-enabled test suite

`./build.sh test` SHALL run `go test -race -count=1 ./...` inside the pinned
golang container via the compose `test` profile, with a writable build cache
and module cache in named volumes, and with `DATABASE_URL` pointing at the
compose `db` service so integration tests can migrate a real database. The
test service SHALL run on the project network so it can resolve `db` by
service name.

#### Scenario: tests pass in the container

- **WHEN** `./build.sh test` runs against a tree whose tests all pass
- **THEN** the command exits 0

#### Scenario: integration tests reach the database

- **WHEN** `./build.sh test` runs
- **THEN** the test container resolves the `db` service name and its
  `DATABASE_URL` connects to the Postgres service

### Requirement: Hardened local run

`compose.yaml` SHALL define a `dashboard` service built from the Dockerfile
with `read_only: true`, `user: "65532"`, `cap_drop: [ALL]`,
`security_opt: [no-new-privileges:true]`, publishing port 8080, mounting
`./config.compose.yaml` read-only at `/config.yaml`, and waiting for the `db`
service to be healthy. It SHALL define a container healthcheck that runs
`["/dashboard","healthcheck"]`. `./build.sh up` SHALL start it and
`./build.sh down` SHALL stop and remove it.

#### Scenario: the stack serves health after up

- **WHEN** `./build.sh up` completes and `GET http://localhost:8080/healthz`
  is sent
- **THEN** the response status is 200
- **AND** `./build.sh down` leaves no running containers for the project

#### Scenario: compose healthcheck passes

- **WHEN** the dashboard container is up and the database is reachable
- **THEN** its compose healthcheck reports healthy

## ADDED Requirements

### Requirement: Local database service

`compose.yaml` SHALL define a `db` service using the pinned
`postgres:18-alpine` digest from PLAN.md §3, with the dummy inline password
`dashboard` (local use only, per PLAN.md §0), a `pg_isready` healthcheck, and
its data in a named volume.

#### Scenario: database comes up healthy

- **WHEN** `./build.sh up` runs
- **THEN** the `db` service reports healthy via `pg_isready`
- **AND** its data survives in the named volume across `down`/`up`