# Spec Delta

## MODIFIED Requirements

### Requirement: Pinned, container-only toolchain

All Go, Postgres and scanning commands SHALL run inside containers started
through `build.sh`. The build/test image SHALL be the pinned
`golang:1.27-trixie` digest from PLAN.md §3, and the runtime image SHALL be
`gcr.io/distroless/static-debian13:nonroot` pinned by digest. Every image
pin SHALL be the tag's multi-arch OCI index digest, so the same pin resolves
to the amd64 image on the x86_64 host and to the arm64 image in CI. The
binary SHALL be built with `CGO_ENABLED=0` (static). No command SHALL
install anything on the host.

#### Scenario: lint runs in a container

- **WHEN** `./build.sh lint` runs
- **THEN** `gofmt -l` and `go vet ./...` execute inside the pinned golang
  container with the project mounted read-only
- **AND** the command fails if any file is listed by `gofmt -l` or `go vet`
  reports a problem

#### Scenario: only pinned images are used

- **WHEN** the Dockerfile, the compose files or `build.sh` reference build,
  runtime, database or scanner images
- **THEN** every reference carries a digest pinned as approved in PLAN.md §3
- **AND** that digest is the tag's multi-arch OCI index digest, not a
  single-platform manifest digest

#### Scenario: one pin serves both architectures

- **WHEN** a pinned index digest is resolved for `linux/amd64` and for
  `linux/arm64`
- **THEN** the amd64 entry is the single-platform manifest digest pinned
  before this change, so amd64 builds use the same image as before
- **AND** the arm64 entry is an image of the same version

### Requirement: Hardened vulnerability scan

`./build.sh scan` SHALL run the PLAN.md §3 pinned Trivy image
(`TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36"`,
the multi-arch index digest of `aquasec/trivy:0.77.0`)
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

## ADDED Requirements

### Requirement: Native arm64 CI build

The CI workflow SHALL run `./build.sh all` on every push to the default
branch and on every pull request, in a `build` job on GitHub's native arm64
Linux runner (`ubuntu-24.04-arm`), without emulation. The job SHALL hold
only the read-only `contents: read` token. Local `build.sh` runs keep the
host's native architecture.

#### Scenario: CI tests an arm64 image

- **WHEN** a push or a pull request triggers the workflow
- **THEN** the `build` job runs on an arm64 runner and `./build.sh all`
  lints, tests, builds, scans and smoke-tests a `linux/arm64`
  `home-dashboard` image
- **AND** any failing stage fails the job

#### Scenario: local builds stay amd64

- **WHEN** `./build.sh image` runs on the owner's x86_64 host
- **THEN** it builds a `linux/amd64` image from the same pins

### Requirement: Publish the tested image to GHCR

On a push to the default branch, after the `build` job succeeds, CI SHALL
push the exact image that passed `./build.sh all` to
`ghcr.io/<owner>/<repo>` (lowercased) under two tags: the `VERSION` file's
content and `latest`. The published image SHALL be arm64 only, with no
multi-platform manifest. Pull requests SHALL never publish. The dashboard
image SHALL carry the `org.opencontainers.image.source` label naming the
repository.

#### Scenario: a default-branch push publishes both tags

- **WHEN** a push to the default branch passes the `build` job
- **THEN** `ghcr.io/sigurs/home-dashboard:<VERSION>` and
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

### Requirement: Least-privilege publish job

Only the `publish` job SHALL hold `packages: write`; the workflow default and
the `build` job SHALL keep `contents: read`. The `publish` job SHALL NOT
check out or run repository code: it loads the image the `build` job
handed over, tags it, logs in to `ghcr.io` with `GITHUB_TOKEN` passed on
stdin, and pushes. The workflow SHALL trigger on `pull_request`, never on
`pull_request_target`.

#### Scenario: write access is confined to the publish job

- **WHEN** `.github/workflows/build.yml` is inspected
- **THEN** `packages: write` appears only in the `publish` job
- **AND** the `publish` job has no checkout step and runs no script from
  the repository

#### Scenario: the token never appears on a command line

- **WHEN** the `publish` job logs in to `ghcr.io`
- **THEN** the token is read with `docker login --password-stdin`, never
  passed as an argument

#### Scenario: fork code never runs with write access

- **WHEN** the workflow's triggers are inspected
- **THEN** it uses `pull_request` and not `pull_request_target`
