# Tasks: phase-01-scaffold

## 1. Module and repo files

- [x] 1.1 Pull the pinned `golang:1.27-trixie` image, read its `go version`, and create `go.mod` (module `github.com/sigurs/home-dashboard`, matching `go` directive). Stdlib only.
- [x] 1.2 Pull `gcr.io/distroless/static-debian13:nonroot`, record its digest in NOTES.md (Decisions), and note the host SELinux mode for mount flags.
- [x] 1.3 Create `VERSION` (`0.1.0`), `.gitignore` (`.env`, `internal/about/licenses.json`) and `.dockerignore`.

## 2. Server

- [x] 2.1 `web/static/app.css` with the fifteen Tokyo Night custom properties (§8) in `:root` and no other colour literals; `web/templates/index.html` as an empty themed placeholder page linking the stylesheet.
- [x] 2.2 `internal/web`: `NewMux()` with embedded templates/static, `GET /healthz` → 200, `GET /` → index page, `GET /static/app.css` served.
- [x] 2.3 `cmd/dashboard/main.go`: `-listen` flag (default `:8080`), `http.Server`, graceful shutdown on SIGTERM/SIGINT.
- [x] 2.4 Tests in `internal/web` via `httptest`: healthz 200, index 200 and links the stylesheet, app.css defines all fifteen custom properties.

## 3. Build pipeline

- [x] 3.1 `Dockerfile`: pinned golang build stage (`CGO_ENABLED=0`, `-trimpath`), digest-pinned distroless `dashboard` stage (`USER 65532`, `ENTRYPOINT ["/dashboard"]`); structured for the phase-6 `mockapi` target.
- [x] 3.2 `compose.yaml`: hardened `dashboard` service (read_only, user 65532, cap_drop ALL, no-new-privileges, 8080:8080) and a `test`-profile service running `go test -race -count=1 ./...` read-only with cached volumes.
- [x] 3.3 `build.sh` (bash, `set -euo pipefail`, `CONTAINER=${CONTAINER:-podman}`): `tidy` (read-write), `lint` (gofmt + vet, read-only), `test` (compose test profile, `timeout 600`), `image` (build dashboard target tagged `home-dashboard:$(cat VERSION)`, print size, fail at ≥ 30 MB), `up`, `down`, `logs`; structured for `scan`/`smoke`/`all`.

## 4. Acceptance criteria (PLAN.md §11 phase 1 check)

- [x] 4.1 `./build.sh lint` passes.
- [x] 4.2 `./build.sh test` passes (includes the httptest tests from 2.4).
- [x] 4.3 `./build.sh image` passes and the image is under 30 MB.
- [x] 4.4 `./build.sh up`, then `GET http://localhost:8080/healthz` returns 200, then `./build.sh down` leaves nothing running.