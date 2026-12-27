# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
