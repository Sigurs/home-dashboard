# Design: phase-01-scaffold

## Context

Greenfield Go project. See proposal.md for motivation. Constraints from
PLAN.md §0 and §3: containers only (podman 5.7 + podman-compose 1.5 on the
host, no docker), stdlib only, images pinned exactly as approved. The repo
layout is fixed by PLAN.md §4; this phase creates only the parts phase 1
needs (`cmd/dashboard/`, `internal/web/`, `web/`, top-level build files).

## Goals / Non-Goals

**Goals:** a working `lint → test → image → up` loop through `build.sh`; a
server that answers `/healthz` and serves a themed empty page; a Dockerfile
and compose file whose shape later phases extend without rework.

**Non-Goals:** config loading, database, mockapi, scans, smoke tests, the
about page. No compose `healthcheck` and no `healthcheck` subcommand yet —
they become meaningful with the DB ping (phase 2).

## Decisions

- **Server shape.** `cmd/dashboard/main.go` parses a `-listen` flag
  (default `:8080`) and runs `http.Server`. Handlers live in
  `internal/web`: `NewMux()` builds an `http.ServeMux` with `/healthz`,
  `/` and `/static/`. Templates and static files are embedded with
  `go:embed` from `web/templates/` and `web/static/` (matches §4 and §3).
  Alternative — everything in `main.go`: rejected, later phases need
  `internal/web` anyway and this matches the planned layout.
- **`/healthz` is a static 200.** The DB ping that gates it arrives in
  phase 2 (§6). Recorded in NOTES.md as the plan left this open.
- **No `-ldflags` version injection yet.** `internal/about` does not exist
  until phase 8, so the Dockerfile builds plainly for now; the ldflags line
  from §10 slots in with that phase. Recorded in NOTES.md.
- **Dockerfile stages.** `build` (pinned golang image, `CGO_ENABLED=0`,
  `-trimpath`) and `dashboard` (digest-pinned distroless `nonroot`,
  `USER 65532`, `ENTRYPOINT ["/dashboard"]`). The `mockapi` target comes in
  phase 6; the file is structured so it is a copy of the dashboard stage.
- **Distroless pin.** Pinned by the digest of the first pull
  (`podman image inspect --format '{{.Digest}}'`), recorded in NOTES.md per
  §3.
- **compose test service.** Pinned golang image, project mounted read-only at
  `/src`, `GOCACHE`/`GOMODCACHE` in named volumes, `GOFLAGS=-buildvcs=false`,
  command `go test -race -count=1 ./...`. The §10 copy-to-`/tmp/src` trick is
  only needed once `go generate` writes `licenses.json` (phase 8), so phase 1
  runs directly in the read-only mount. Recorded in NOTES.md.
- **compose tooling.** `build.sh` uses `CONTAINER=${CONTAINER:-podman}` for
  container runs and a separate `COMPOSE=${COMPOSE:-podman-compose}` for
  compose commands (podman-compose is a separate binary on this host).
- **SELinux.** Mounts get the `:Z`/`:z` relabel suffix only if the host
  actually enforces SELinux (checked during implementation; recorded in
  NOTES.md).
- **Image size check.** `build.sh image` compares
  `podman image inspect --format '{{.Size}}'` (bytes) against 30 MiB and
  fails above it.
- **No compose healthcheck, no `db` service** in phase 1 (phase 2 adds both).

## Risks / Trade-offs

- podman-compose 1.5 may differ from docker compose in profile/volume
  handling → run each subcommand against the real host during the phase
  check and record any workaround in NOTES.md.
- First pulls of the pinned images are slow → run them with generous
  timeouts, in the background when needed.
- The golang image's exact patch version decides the `go` directive in
  `go.mod` → set it from `go version` inside the pulled image, not guessed.

## Migration Plan

None — nothing is deployed yet. Rollback is `git revert` of the phase commit
(orchestrator's job).

## Open Questions

- (none)