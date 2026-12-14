# Spec Delta

## MODIFIED Requirements

### Requirement: build.sh subcommands

`build.sh` SHALL be bash with `set -euo pipefail` and
`CONTAINER=${CONTAINER:-podman}`, and SHALL provide the subcommands `tidy`,
`lint`, `test`, `image`, `scan`, `up`, `down`, `logs`, `smoke` and `all`.
`tidy` SHALL be the only subcommand that mounts the project read-write.
Long-running commands SHALL be wrapped in `timeout` (600 s for `test` and
`scan`, 120 s for health waits). `all` SHALL run `lint test image scan
smoke` in order.

#### Scenario: tidy is read-write, lint and test are read-only

- **WHEN** any of `tidy`, `lint` or `test` runs
- **THEN** `tidy` mounts the project read-write
- **AND** `lint` and `test` mount it read-only

#### Scenario: all runs every stage in order

- **WHEN** `./build.sh all` runs
- **THEN** the stages execute in the order lint, test, image, scan, smoke
- **AND** the command exits non-zero as soon as any stage fails

## ADDED Requirements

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
titles; (2) the fragment endpoints `tiles`, `checks`, `electricity`,
`internet`, `wifi`, `health`, `devices` all return 200 and the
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