## MODIFIED Requirements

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
