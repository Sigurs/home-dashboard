# build-pipeline Specification

## Purpose
The containerized workflow that builds, tests, scans and runs the dashboard
with podman, so no Go toolchain or other dependency is ever installed on the
host, and every image and dependency is used exactly as pinned in PLAN.md §3.

## Requirements

### Requirement: Pinned, container-only toolchain

All Go, Postgres and scanning commands SHALL run inside containers started
through `build.sh`. The build/test image SHALL be the pinned
`golang:1.27-trixie` digest from PLAN.md §3, and the runtime image SHALL be
`gcr.io/distroless/static-debian13:nonroot` pinned by digest. The binary SHALL
be built with `CGO_ENABLED=0` (static). No command SHALL install anything on
the host.

#### Scenario: lint runs in a container

- **WHEN** `./build.sh lint` runs
- **THEN** `gofmt -l` and `go vet ./...` execute inside the pinned golang
  container with the project mounted read-only
- **AND** the command fails if any file is listed by `gofmt -l` or `go vet`
  reports a problem

#### Scenario: only pinned images are used

- **WHEN** the Dockerfile or compose file reference build, runtime, database
  or scanner images
- **THEN** every reference carries a digest pinned as approved in PLAN.md §3

### Requirement: build.sh subcommands

`build.sh` SHALL be bash with `set -euo pipefail` and
`CONTAINER=${CONTAINER:-podman}`, and SHALL provide the subcommands `tidy`,
`lint`, `test`, `image`, `up`, `down` and `logs`. `tidy` SHALL be the only
subcommand that mounts the project read-write. Long-running commands SHALL be
wrapped in `timeout` (600 s for `test`, 120 s for health waits). The subcommand
set SHALL be structured so that `scan`, `smoke` and `all` can be added in
later phases without restructuring.

#### Scenario: tidy is read-write, lint and test are read-only

- **WHEN** any of `tidy`, `lint` or `test` runs
- **THEN** `tidy` mounts the project read-write
- **AND** `lint` and `test` mount it read-only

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

### Requirement: Image build and size budget

`./build.sh image` SHALL build the `dashboard` target, tag it
`home-dashboard:$(cat VERSION)`, print the image size, and fail if the image
is 30 MB or larger. The `mockapi` target SHALL be added to the same flow in a
later phase.

#### Scenario: image is within budget

- **WHEN** `./build.sh image` builds the dashboard image
- **THEN** the image size is printed
- **AND** the command succeeds only if the size is under 30 MB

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

### Requirement: Local database service

`compose.yaml` SHALL define a `db` service using the pinned
`postgres:18-alpine` digest from PLAN.md §3, with the dummy inline password
`dashboard` (local use only, per PLAN.md §0), a `pg_isready` healthcheck, and
its data in a named volume.

#### Scenario: database comes up healthy

- **WHEN** `./build.sh up` runs
- **THEN** the `db` service reports healthy via `pg_isready`
- **AND** its data survives in the named volume across `down`/`up`
