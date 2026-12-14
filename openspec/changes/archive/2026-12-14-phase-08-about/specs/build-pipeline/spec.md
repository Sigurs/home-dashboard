# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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