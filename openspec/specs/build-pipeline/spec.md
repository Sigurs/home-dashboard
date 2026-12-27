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
`lint`, `test`, `image`, `scan`, `up`, `down`, `logs`, `smoke`, `visual` and
`all`. `tidy` SHALL be the only subcommand that mounts the project read-write;
`visual` SHALL mount only its output folder writable.
Long-running commands SHALL be wrapped in `timeout` (600 s for `test` and
`scan`, 120 s for health waits). `all` SHALL run `lint test image scan
smoke` in order, without `visual`.

#### Scenario: tidy is read-write, lint and test are read-only

- **WHEN** any of `tidy`, `lint` or `test` runs
- **THEN** `tidy` mounts the project read-write
- **AND** `lint` and `test` mount it read-only

#### Scenario: all runs every stage in order

- **WHEN** `./build.sh all` runs
- **THEN** the stages execute in the order lint, test, image, scan, smoke
- **AND** the command exits non-zero as soon as any stage fails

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
fixtures under `/rest/...` (interface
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
project, except that `visual` writes its output folder. `internal/about/licenses.json` SHALL stay gitignored: generated,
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

### Requirement: Hardened vulnerability scan

`./build.sh scan` SHALL run the PLAN.md §3 pinned Trivy image
(`TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:2549d88efbca87517ad102cbd43e741624b5ecd04cb86fa17798774f5a80844c"`)
as a container — never installed on the host — with `--severity
CRITICAL,HIGH --exit-code 1`, wrapped in `timeout 600`, and SHALL scan two
targets. (1) `trivy fs` on the project, with the project mounted
read-only and the Trivy DB cache in a named volume so repeat runs reuse
the downloaded database. (2) each built image (`home-dashboard` and
`home-dashboard-mockapi`): `podman save` to a scratch directory that is
cleaned up afterwards, then `trivy image --input <tar>` in the same
container pattern. The scan container SHALL NOT mount the docker/podman
socket or any host credentials. Any CRITICAL or HIGH finding SHALL fail
the command. Findings SHALL be dispositioned per PLAN.md §11 row 9: fix
what is genuinely ours, record third-party CVEs (CVE, package, installed
and fixed versions) in `NOTES.md`, and use `.trivyignore` only with a
per-line reason comment.

#### Scenario: the filesystem scan is read-only and cached

- **WHEN** `./build.sh scan` runs
- **THEN** `trivy fs` executes in the pinned Trivy container with the
  project mounted read-only
- **AND** the Trivy database cache lives in a named volume, so the second
  run does not re-download the database

#### Scenario: image scans need no container socket

- **WHEN** the image scan target runs for `home-dashboard` or
  `home-dashboard-mockapi`
- **THEN** the image is exported with `podman save` to a scratch directory
  and scanned with `trivy image --input`
- **AND** the scan container mounts no docker/podman socket
- **AND** the scratch directory is removed after the scan

#### Scenario: a CRITICAL or HIGH finding fails the scan

- **WHEN** any scanned target has a CRITICAL or HIGH finding that is not
  dispositioned by a documented `.trivyignore` entry
- **THEN** `./build.sh scan` exits non-zero

### Requirement: Smoke checks against the running stack

`./build.sh smoke` SHALL start the compose stack (`up`), wait for
`http://localhost:8080/healthz` in a polling loop bounded by
`timeout 120`, run the five PLAN.md §10 checks against localhost with
plain curl and grep (no new dependencies), and then run `down` — `down`
SHALL run even when a check fails. Each check SHALL print `PASS` or `FAIL`
with a short label, and any `FAIL` SHALL make the command exit non-zero.
The checks are: (1) `/` returns 200 and contains the seeded short-link
titles; (2) the fragment endpoints `checks`, `electricity`,
`internet`, `wifi`, `devices`, `prs` all return 200 and the
electricity fragment contains `c/kWh`; (3) a same-origin `POST /bookmarks`
with the real form fields adds a bookmark, and the same POST with
`Origin: http://evil.example` returns 403; (4) `/api/export` is valid JSON
that includes the bookmark added in check 3; (5) `/about` lists
`github.com/jackc/pgx/v5`.

#### Scenario: the smoke run cleans up

- **WHEN** any of the five checks fails
- **THEN** `compose down` still runs before `./build.sh smoke` exits
- **AND** the exit code is non-zero

#### Scenario: the cross-origin check really sends the header

- **WHEN** check 3 sends the evil POST
- **THEN** the request carries `Origin: http://evil.example`
- **AND** the response status is 403

### Requirement: SNMP test agent

`compose.yaml` SHALL define an `snmpd` service that runs a real SNMP agent with
dummy SNMPv3 credentials, for the test profile and the local stack. It SHALL be
built from a base image pinned by digest, publish no host port, and be hardened
like the other services. It SHALL NOT be part of the dashboard image or of
`compose.deploy.yaml`.

#### Scenario: tests read from a real agent

- **WHEN** `./build.sh test` runs
- **THEN** the integration test reads CPU and memory utilization from the
  `snmpd` service over authenticated and encrypted SNMPv3

#### Scenario: local stack shows metrics

- **WHEN** `./build.sh up` runs and the example check has run once
- **THEN** the status checks panel shows its metrics line

### Requirement: SNMP test agent image is scanned

`./build.sh image` SHALL build the SNMP test agent image and `./build.sh scan`
SHALL scan it the same way as the other built images.

#### Scenario: scan covers the agent image

- **WHEN** `./build.sh scan` runs
- **THEN** the agent image is scanned, and a CRITICAL or HIGH finding without a
  documented exception fails the command

### Requirement: Fake GitHub data in the local stack

The `mockapi` service SHALL answer the GitHub requests of the dashboard with made-up pull requests that
cover every status, a private repository, a bot author and a title containing HTML. It SHALL require an
`Authorization: Bearer` header with any value. The dashboard's tests SHALL use the same data, and
`config.compose.yaml` SHALL point `github.api_url` at the service with a dummy token.

#### Scenario: local stack without a token

- **WHEN** `./build.sh up` runs without `GITHUB_TOKEN` and the dashboard has polled once
- **THEN** the pull request panel shows the made-up entries and nothing is sent to GitHub

### Requirement: Browser image is scanned

The browser image of `./build.sh visual` SHALL use a base image pinned by digest. When it exists locally,
`./build.sh scan` SHALL scan it the same way as the other images; when it does not, the scan SHALL NOT build it
or fail.

#### Scenario: the image exists

- **WHEN** `./build.sh scan` runs after `./build.sh visual`
- **THEN** the browser image is scanned, and a CRITICAL or HIGH finding without a documented exception fails the
  command

#### Scenario: the image does not exist

- **WHEN** `./build.sh scan` runs in CI, where `visual` never ran
- **THEN** the other targets are scanned as before
