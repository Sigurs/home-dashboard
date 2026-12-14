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
service name. Because `go generate` writes the gitignored
`internal/about/licenses.json` into the source tree and `/src` is mounted
read-only, the test service SHALL copy `/src` to a writable `/tmp/src`, run
`go generate ./...` there, and run the tests from the copy (PLAN.md §10).

#### Scenario: tests pass in the container

- **WHEN** `./build.sh test` runs against a tree whose tests all pass
- **THEN** the command exits 0

#### Scenario: integration tests reach the database

- **WHEN** `./build.sh test` runs
- **THEN** the test container resolves the `db` service name and its
  `DATABASE_URL` connects to the Postgres service

#### Scenario: licenses are generated before the tests compile

- **WHEN** `./build.sh test` runs on a bare checkout without
  `internal/about/licenses.json`
- **THEN** the test service generates it in the writable copy before
  `go test`, so packages embedding it compile

### Requirement: Image build and size budget

`./build.sh image` SHALL build BOTH the `dashboard` and the `mockapi`
targets of the Dockerfile, tag them `home-dashboard:$(cat VERSION)` and
`home-dashboard-mockapi:$(cat VERSION)`, print the image sizes, and fail if
the dashboard image is 30 MB or larger. The `mockapi` stage SHALL use the
same digest-pinned distroless base as the dashboard stage and run the mockapi
binary.

#### Scenario: image is within budget

- **WHEN** `./build.sh image` builds the dashboard image
- **THEN** the image size is printed
- **AND** the command succeeds only if the size is under 30 MB

#### Scenario: both images build

- **WHEN** `./build.sh image` runs
- **THEN** both the dashboard and the mockapi images are built and their
  sizes printed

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

### Requirement: mockapi local test double

`compose.yaml` SHALL define a `mockapi` service built from the Dockerfile's
`mockapi` target, serving on port 8081 inside the project network only — no
published host port — hardened like the other services (read-only, non-root,
capabilities dropped, no-new-privileges). It SHALL serve the MikroTik REST
fixtures under `/rest/...` (system resource, system health, interface
counters, address, the registration table, DHCP leases) requiring a Basic
auth header (any credentials), and the spot-price fixture at
`/TodayAndDayForward`. The fixture package SHALL be the single source of
truth for both the service and the dashboard's tests: the WAN byte counters
SHALL rise with elapsed time so traffic rates move between polls, and the
prices SHALL be generated around "today" in Europe/Helsinki at runtime —
never as literal committed timestamps (PLAN.md §0). `config.compose.yaml`
SHALL point the dashboard's `mikrotik.base_url` at `http://mockapi:8081`
with dummy credentials while the electricity URL stays
`http://mockapi:8081/TodayAndDayForward`.

#### Scenario: the stack serves fixture data end to end

- **WHEN** `./build.sh up` runs and the dashboard has polled at least once
- **THEN** `GET /` returns 200 with the router panels populated from
  mockapi and the electricity panel showing generated data

#### Scenario: counters rise between reads

- **WHEN** two requests to the mockapi interface endpoint are made some time
  apart
- **THEN** the reported byte counters are higher in the second response

#### Scenario: the test profile keeps working

- **WHEN** `./build.sh test` runs
- **THEN** the test service still compiles and runs `go test -race
  -count=1 ./...` with `DATABASE_URL` pointing at `db`, now including the
  mikrotik tests that serve the same fixture package from `httptest`

### Requirement: Build-time license generation and version injection

The Dockerfile build stage SHALL run `go generate ./...` after copying the
sources and before building, so `internal/about/licenses.json` exists when
the embedded package compiles. BOTH `go build` commands (dashboard and
mockapi) SHALL inject the version with
`-ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)"`,
keeping `-trimpath` and `CGO_ENABLED=0`. `./build.sh lint` SHALL keep the
project mounted read-only, but `go vet` SHALL run against a writable copy on
which `go generate ./...` has run (the embed makes `go vet` fail on a bare
checkout otherwise); `tidy` remains the only subcommand that writes to the
project. `internal/about/licenses.json` SHALL stay gitignored: generated,
never committed.

#### Scenario: release images carry the version

- **WHEN** `./build.sh image` builds the dashboard image
- **THEN** `GET /about` on that build shows the `VERSION` file's content
  (0.1.0), proving the `-ldflags -X` injection worked

#### Scenario: licenses are generated in the image build

- **WHEN** the Dockerfile build stage runs
- **THEN** `go generate ./...` completes before `go build`, and the binary
  embeds the generated license list

#### Scenario: lint passes on a bare checkout

- **WHEN** `./build.sh lint` runs on a tree without
  `internal/about/licenses.json`
- **THEN** `gofmt -l` and `go vet ./...` still pass, because vet runs on a
  generated writable copy
