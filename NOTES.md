# NOTES

Running PLAN.md phase by phase, per §0: one subagent per phase (propose → apply),
the orchestrator verifies the phase check, has it reviewed, archives the OpenSpec
change and commits. This file records decisions, deviations, proposals and blockers.

## Status

- 2026-12-13: Run started. Environment verified: podman 5.7.0, podman-compose 1.5.0,
  openspec CLI 2.1.0, branch `master`. Removed an empty `phase-01-scaffold` skeleton
  (0 artifact files) so phase 1 can propose cleanly.
- 2026-12-13: Phase 1 (scaffold) implemented and its check passed: `build.sh lint`,
  `test`, `image` (11 MiB, under 30 MB) and `up` + `curl /healthz` → 200 + `down`.
  OpenSpec change `phase-01-scaffold` ready for review and archive.

## Decisions

### Phase 1 (scaffold)

- **`/healthz` is a static 200** in phase 1; the DB ping that gates it comes
  with phase 2 (§6). No compose `healthcheck` and no `healthcheck` subcommand
  yet either — they only become meaningful with the DB (phase 2).
- **Distroless runtime image pinned** at first pull to
  `gcr.io/distroless/static-debian13:nonroot@sha256:89e00a7e78df216bcbf495e7f43135f03ddbd3e98024a4104731872d6c8cf3c6`
  (per §3; `podman image inspect --format '{{.Digest}}'`).
- **No `-ldflags` version injection yet** even though §10 shows it: the
  `internal/about` package does not exist until phase 8, so the Dockerfile
  builds plainly (`CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w"`) for now.
- **go.mod** uses `go 1.27`; the pinned image ships go1.27.5. Stdlib only.
- **Embed lives in a root `web` package** (`web/web.go`): `go:embed` cannot
  reference `../..`, so the FS over `templates/` and `static/` is exposed
  there and `internal/web` imports it. This matches the §4 layout otherwise.
- **compose test service** runs `go test -race -count=1 ./...` directly in the
  read-only mount. The §10 copy-to-`/tmp/src` trick is only needed once
  `go generate` writes `licenses.json` (phase 8), so it will be introduced
  there. `GOCACHE`/`GOMODCACHE` are named volumes; no `:U` needed because the
  container runs as root and rootless podman maps it correctly.
- **podman-compose quirks (rootless):** `podman-compose run` for the test
  service created a project network whose netns cleanup failed with
  "rootless netns: kill network process: permission denied" (harmless but
  noisy, exit code stayed 0). Fixed by `network_mode: host` on the test
  service — the tests need no service discovery. podman-compose also prints a
  benign "input device is not a TTY" warning on `run`; left as is.
- **`build.sh`** keeps `CONTAINER=${CONTAINER:-podman}` per §10 and adds a
  separate `COMPOSE=${COMPOSE:-podman-compose}` because podman-compose is a
  separate binary on this host. Image size is checked against 30 MiB
  (30 × 1024 × 1024 bytes) from `podman image inspect --format '{{.Size}}'`.
- **SELinux:** no enforcing SELinux on the host (no `getenforce`); plain
  mounts without `:Z` work for lint/test/build.
- **`.dockerignore` excludes `.env*`** (review finding, fixed before commit):
  `COPY . .` in the build stage must never sweep local secret files into image
  layers or the build cache.
- **Phase-2 note (review finding):** the compose test service uses
  `network_mode: host` (workaround for the rootless netns-cleanup noise). With
  host networking the test container cannot resolve the compose service name
  `db`, so phase 2 must either return the test service to the project network
  (tolerating the cosmetic netns error, exit code stays 0) or publish `db` on
  the host and point `DATABASE_URL` at `localhost`. Decide and record in phase 2.
- **Review verdict:** the read-only review of the phase-1 diff found the
  `.dockerignore` issue (fixed) and the two notes above; everything else
  (pins, theme, hardening, Go code, OpenSpec artifacts, NOTES accuracy) passed.
- **cap_drop: ALL is expanded by podman:** `podman inspect` shows the explicit
  list of capabilities podman knows how to drop instead of the literal `ALL`
  (verified against a plain `podman run --cap-drop ALL`); the hardening is
  applied, just rendered differently than under docker.

## Proposed

- (dependencies the plan does not allow; with the workaround used)

## Blocked

- (none yet)

## Out of scope ideas

- login, Wake-on-LAN, notifications, per-client traffic, ping (ICMP) checks (PLAN.md §1).

## Owner must check by hand

- (filled at end of run)