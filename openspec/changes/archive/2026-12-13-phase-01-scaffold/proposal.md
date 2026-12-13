# Proposal

## Why

The project has no code yet. Phase 1 of PLAN.md §11 lays the scaffold every later
phase builds on: a Go module, a containerized build/test pipeline that works with
podman, and a minimal web server that proves the pipeline end to end (build,
run, health check).

## What Changes

- Create `go.mod` (module `github.com/sigurs/home-dashboard`, Go 1.27, stdlib only —
  pgx/yaml arrive in phase 2).
- Add `VERSION` file with `0.1.0`.
- Add multi-stage `Dockerfile`: pinned `golang:1.27-trixie` build stage,
  digest-pinned `gcr.io/distroless/static-debian13:nonroot` runtime stage
  (`CGO_ENABLED=0`, static binary, `USER 65532`). Structured so the `mockapi`
  target slots in later without rework; not built in this phase.
- Add `compose.yaml` with a hardened `dashboard` service (read_only, user 65532,
  cap_drop ALL, no-new-privileges, port 8080:8080) and a `test`-profile service
  that runs `go test -race -count=1 ./...`.
- Add `build.sh` (bash, `set -euo pipefail`, `CONTAINER=${CONTAINER:-podman}`)
  with subcommands `tidy`, `lint`, `test`, `image`, `up`, `down`, `logs`;
  structured so `scan`, `smoke`, `all` slot in later phases.
- Add `.gitignore` (`.env`, `internal/about/licenses.json`).
- Add a minimal web server (`cmd/dashboard/main.go`, `internal/web`): `/healthz`
  returns 200 (static for now; the DB ping comes in phase 2) and `/` serves an
  empty index page themed with the Tokyo Night palette (PLAN.md §8) as CSS
  custom properties in `web/static/app.css`.
- Add a first test: the `/healthz` and index handlers via `httptest`.

## Capabilities

### New Capabilities

- `dashboard-server`: the HTTP surface of the app — `/healthz` returns 200, and
  `/` serves the index page styled with the Tokyo Night theme.
- `build-pipeline`: the containerized build, test and run workflow — pinned
  images, `build.sh` subcommands, hardened compose services, and the image size
  budget (under 30 MB).

### Modified Capabilities

- (none — `openspec/specs/` is empty)

## Impact

- New files: `go.mod`, `VERSION`, `Dockerfile`, `compose.yaml`, `build.sh`,
  `.gitignore`, `.dockerignore`, `cmd/dashboard/main.go`, `internal/web/`,
  `web/templates/`, `web/static/app.css`.
- No third-party dependencies; no existing behavior changes.
- Later phases extend the Dockerfile (`mockapi` target), compose (`db`,
  `mockapi` services), and `build.sh` (`scan`, `smoke`, `all`).