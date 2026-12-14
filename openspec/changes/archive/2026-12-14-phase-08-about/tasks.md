# Tasks: phase-08-about

## 1. internal/about package

- [x] 1.1 `internal/about/about.go`: `var Version string` (the §9 `-ldflags -X` target) + `displayVersion()` falling back to `dev` when empty (recorded); `License` struct (`module`, `version`, `license_name`, `text` JSON tags); `LoadLicenses()` reading the **embedded** `licenses.json` (`//go:embed licenses.json` — recorded: §9 generates before compiling; empty/malformed → nil, page degrades); `Register(mux *http.ServeMux)` adding `GET /about` (recorded: handler lives here, mirroring `links.Register`; no DB, no config); template parsed from `web/templates/about.html`.
- [x] 1.2 `internal/about/generate.go`: the `//go:generate go run github.com/sigurs/home-dashboard/tools/genlicenses` directive (absolute package path — `go generate` runs the directive from `internal/about/`, where a relative `./tools/genlicenses` would not resolve).
- [x] 1.3 `web/templates/about.html`: `{{define "about"}}` page — app name, version, one `<details>/<summary>` per license (no JS; html/template escapes everything); "licenses unavailable" branch when the list is empty; back link to `/`.
- [x] 1.4 `web/static/app.css`: about/license list styles using only theme variables (TestTheme stays green).
- [x] 1.5 `web/templates/index.html`: replace the phase-3 placeholder `<span>` with `<a href="/about" class="icon-btn" title="About">ⓘ</a>` at the right end of `.topbar-right`; `TestIndexPage` gains the `href="/about"` assertion (no placeholder left).
- [x] 1.6 `cmd/dashboard/main.go`: `about.Register(mux)` next to `links.Register`.
- [x] 1.7 Tests (`internal/about/about_test.go`, no DB needed, nothing skipped under `./build.sh test`): `/about` → 200 with app name + rendered version; `displayVersion` table (`""` → `dev`, `"9.9.9"` → `9.9.9`); template degradation with empty licenses ("licenses unavailable" + version); generated-list assertions — page contains `github.com/jackc/pgx/v5`, `SortableJS` and `<details>` markup when licenses loaded (skip-guard if empty).

## 2. tools/genlicenses

- [x] 2.1 `tools/genlicenses/main.go` (stdlib-only): `moduleRoot()` via `go env GOMOD` (go generate runs the tool from `internal/about/`); `collect(root)` runs `go list -deps -f '{{with .Module}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}' ./cmd/dashboard` with `cmd.Dir = root` (recorded format — the `{{with}}` guard skips the stdlib, verified on go1.27.5), dedupes by module path, sorts by path; per module globs `{Dir}/LICENSE*` (first sorted match; recorded), derives the license name from the first lines (MIT / Apache-2.0 / GPL / MPL / BSD-3-Clause wording / first-line fallback), a module without a LICENSE file (the main module) is recorded with empty name/text; adds the Go-stdlib entry (`$(go env GOROOT)/LICENSE`, `runtime.Version()`, BSD-3-Clause) and every `web/static/vendor/*/LICENSE` via the documented `sortable` → `SortableJS` 1.15.7 map (recorded); writes `internal/about/licenses.json` as sorted `json.MarshalIndent` + trailing newline (deterministic). No network beyond the module cache.
- [x] 2.2 `tools/genlicenses/main_test.go`: `collect` from the repo root (`../..`) — entries present for `github.com/jackc/pgx/v5` (non-empty MIT text), `SortableJS`, the Go standard library and the main module; list sorted; two runs byte-identical (determinism). Runs in the test container (module cache warm); no DB.

## 3. Build wiring

- [x] 3.1 `Dockerfile`: `RUN go generate ./...` after `COPY . .` and before the builds (comment: writes the gitignored licenses.json the embed needs); both `go build` commands gain `-X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)` in their `-ldflags` (keeping `-s -w`, `-trimpath`, `CGO_ENABLED=0`); update the stale "arrives with phase 8" comment.
- [x] 3.2 `compose.yaml` test service: `command: bash -c 'cp -a /src /tmp/src && cd /tmp/src && go generate ./... && go test -race -count=1 ./...'` with a comment citing §10 (licenses.json is gitignored and `/src` is read-only). Volumes, env, `depends_on` untouched.
- [x] 3.3 `build.sh` lint: keep the read-only mount; run `gofmt -l` on the mount, then `cp -a /src /tmp/src && cd /tmp/src && go generate ./... && go vet ./...` (the embed makes vet fail on a bare checkout otherwise — recorded; `tidy` stays the only command writing to the project).

## 4. README.md

- [x] 4.1 Setup section: clone, `cp config.example.yaml config.yaml`, provide `DATABASE_URL` + `MIKROTIK_PASSWORD` (env vars / `.env.local`, never committed; optional `SEARXNG_URL`), `./build.sh up` for the local stack (compose + mockapi) — no secrets, no timestamps.
- [x] 4.2 Config reference: every `config.yaml` key with its default (pulled from `config.example.yaml` + `internal/config` defaults/validate), the env-var expansion (`${VAR}`), and the startup validation rules.
- [x] 4.3 `build.sh` usage: the subcommand table (tidy/lint/test/image/up/down/logs) with what each does; `scan`, `smoke` and `all` noted as planned for the hardening phase (recorded choice: mention, don't omit).
- [x] 4.4 Keep the phase-6 MikroTik read-only-user section unchanged; add a short note that `/about` and `licenses.json` are generated at build time (`go generate`, gitignored) and happen automatically in every `build.sh` path.

## 5. Notes

- [x] 5.1 `NOTES.md`: Status entry + Decisions (go:embed choice and its consequences, version fallback `dev`, handler location, go-list format string, LICENSE* glob discovery + main-module handling, vendor name map, license-name heuristic, lint/test copy-to-writable pattern, README mentions scan/smoke/all as planned, app.js stays 149 lines).

## 6. Phase check (PLAN.md §11 row 8 + §10 smoke check 5) — acceptance criteria

- [x] 6.1 `./build.sh lint` green.
- [x] 6.2 `./build.sh test` green: the about tests run (no DB needed) and the genlicenses test passes; confirm `go generate` ran and `licenses.json` exists in the test tree; nothing skipped.
- [x] 6.3 `./build.sh image` green: both images build with the new ldflag, both under 30 MB, `go generate` ran in the build stage.
- [x] 6.4 `./build.sh up` → `/` 200 with the ⓘ top-bar link; `/about` 200 showing version **0.1.0** (proves the ldflag injection, not the fallback) AND listing `github.com/jackc/pgx/v5` AND `SortableJS` AND the `<details>` markup; `/healthz` 200 → `down` clean.