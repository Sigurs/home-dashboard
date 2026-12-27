# Spec Delta

## MODIFIED Requirements

### Requirement: Image build and size budget

`./build.sh image` SHALL build BOTH the `dashboard` and the `mockapi`
targets of the Dockerfile, tag them `home-dashboard:<version>` and
`home-dashboard-mockapi:<version>`, print the image sizes, and fail if
the dashboard image is 30 MB or larger. `<version>` SHALL be the environment
variable `VERSION`, or `dev` when it is unset or empty; `./build.sh scan`
SHALL scan the images with that same tag. The `mockapi` stage SHALL use the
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

#### Scenario: build without a version

- **WHEN** `./build.sh image` runs without `VERSION`
- **THEN** the images are tagged `dev`

#### Scenario: build with a version

- **WHEN** `VERSION=2026.01.02-abcdef0-1 ./build.sh image` runs
- **THEN** the images are tagged `2026.01.02-abcdef0-1`

### Requirement: Build-time license generation and version injection

The Dockerfile build stage SHALL run `go generate ./...` after copying the
sources and before building, so `internal/about/licenses.json` exists when
the embedded package compiles. BOTH `go build` commands (dashboard and
mockapi) SHALL inject the version with
`-ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=<version>"`,
keeping `-trimpath` and `CGO_ENABLED=0`. `<version>` SHALL be the build
argument `VERSION`, `dev` by default, and a change of it alone SHALL NOT
repeat the dependency download. `compose.yaml` SHALL pass the environment
variable `VERSION` to its builds, so the local stack runs the same binary as
the image of `./build.sh image`. `./build.sh lint` SHALL keep the
project mounted read-only, but `go vet` SHALL run against a writable copy on
which `go generate ./...` has run (the embed makes `go vet` fail on a bare
checkout otherwise); `tidy` remains the only subcommand that writes to the
project, except that `visual` writes its output folder. `internal/about/licenses.json` SHALL stay gitignored: generated,
never committed.

#### Scenario: release images carry the version

- **WHEN** `VERSION=2026.01.02-abcdef0-1 ./build.sh image` builds the
  dashboard image
- **THEN** `GET /about` on that build shows exactly `2026.01.02-abcdef0-1`

#### Scenario: local images show dev

- **WHEN** the dashboard image is built without `VERSION`
- **THEN** `GET /about` on that build shows `dev`

#### Scenario: only the version changes

- **WHEN** an image is built again with another `VERSION` and the same sources
- **THEN** the dependency download comes from the build cache

#### Scenario: licenses are generated in the image build

- **WHEN** the Dockerfile build stage runs
- **THEN** `go generate ./...` completes before `go build`, and the binary
  embeds the generated license list

#### Scenario: lint passes on a bare checkout

- **WHEN** `./build.sh lint` runs on a tree without
  `internal/about/licenses.json`
- **THEN** `gofmt -l` and `go vet ./...` still pass, because vet runs on a
  generated writable copy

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
`github.com/jackc/pgx/v5` and shows the version of the build (`VERSION`, or
`dev`).

#### Scenario: the smoke run cleans up

- **WHEN** any of the five checks fails
- **THEN** `compose down` still runs before `./build.sh smoke` exits
- **AND** the exit code is non-zero

#### Scenario: the cross-origin check really sends the header

- **WHEN** check 3 sends the evil POST
- **THEN** the request carries `Origin: http://evil.example`
- **AND** the response status is 403

#### Scenario: the version is missing from the page

- **WHEN** the stack was built with a `VERSION` that `/about` does not show
- **THEN** check 5 prints `FAIL`

### Requirement: Publish the tested image to GHCR

On a push to the default branch, after the `build` job succeeds, CI SHALL
push the exact image that passed `./build.sh all` to
`ghcr.io/<owner>/<repo>` (lowercased) under two tags: the
build's version (see "CI build version") and `latest`. The published image SHALL be arm64 only, with no
multi-platform manifest. Pull requests SHALL never publish. The dashboard
image SHALL carry the `org.opencontainers.image.source` label naming the
repository.

#### Scenario: a default-branch push publishes both tags

- **WHEN** a push to the default branch passes the `build` job
- **THEN** `ghcr.io/sigurs/home-dashboard:<version>` and
  `ghcr.io/sigurs/home-dashboard:latest` point to the same image
- **AND** that image's platform is `linux/arm64`
- **AND** its image ID equals the image the `build` job tested

#### Scenario: pull requests never publish

- **WHEN** a pull request, from a branch or a fork, runs the workflow
- **THEN** the build job saves and uploads no image
- **AND** the `publish` job is skipped

#### Scenario: a failed build publishes nothing

- **WHEN** any `./build.sh all` stage fails on a default-branch push
- **THEN** the `publish` job does not run and no tag changes on GHCR

#### Scenario: the package links to the repository

- **WHEN** the published image's labels are inspected
- **THEN** `org.opencontainers.image.source` is
  `https://github.com/Sigurs/home-dashboard`

#### Scenario: a later push keeps the earlier version

- **WHEN** another push to the default branch is published
- **THEN** the tag of the earlier version still points to its own image
- **AND** `latest` points to the new one

## ADDED Requirements

### Requirement: CI build version

The CI workflow SHALL give each run one version of the form
`YYYY.MM.DD-<hash>-<run number>`, for example `2026.12.28-0a1b2c3-57`: the
committer date in UTC of the commit being built, the first 7 characters of its
hash, and the workflow's run number. It SHALL contain no time of day. The build,
the image tag, the about page and the published tag SHALL all use this version.
The repository SHALL contain no version file.

#### Scenario: a commit made near midnight

- **WHEN** run 57 builds a commit whose committer date is 2026-12-28 in
  Helsinki but still 2026-12-27 in UTC
- **THEN** the version starts with `2026.12.27-` and ends with `-57`

#### Scenario: a run is repeated

- **WHEN** a run is started again on a later day
- **THEN** it uses the same version as the first time
