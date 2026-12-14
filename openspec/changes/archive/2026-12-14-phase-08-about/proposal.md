# Proposal

## Why

Phase 8 of PLAN.md §11 row 8: "About page and license generation. README
covering setup, the MikroTik user, the config reference, `build.sh` usage".
The top bar has carried a disabled ⓘ placeholder since phase 3 ("the real
about page arrives in phase 8"), the Dockerfile has no version injection
(phase-1 note), and nothing generates the third-party license list yet —
while §9 defines the whole feature: `/about` with the version from the
VERSION file (injected via `-ldflags -X`) and every license in the binary,
plus §11 row 8's check that `/about` lists every module of `go list -m all`
that ends up in the binary, plus SortableJS, and §10 smoke check 5 that it
lists `github.com/jackc/pgx/v5`.

## What Changes

- **`internal/about` package** (new): `var Version string` — the `-ldflags
  -X` injection target of §9, rendered as `dev` when empty (plain `go run` /
  `go test` without ldflags; recorded); a `License` struct and
  `LoadLicenses()` reading the **embedded** `licenses.json` (`go:embed`,
  recorded: §9 generates it "before compiling", so the file must exist at
  build — the Dockerfile, test and lint paths all run `go generate` first);
  an empty or malformed file degrades to "licenses unavailable" instead of
  failing. `Register(mux)` adds `GET /about` (recorded: the handler lives
  here, mirroring `links.Register`; /about needs no database or config, so
  its tests run without `DATABASE_URL`).
- **About page** (`web/templates/about.html`): app name, version, and one
  `<details>/<summary>` entry per license — expand/collapse with **no
  JavaScript** (app.js stays at its 149-line budget); html/template escapes
  module names and license text; CSS uses only theme variables.
- **Top bar**: the phase-3 placeholder `<span>` becomes a real
  `<a href="/about" class="icon-btn">ⓘ</a>` at the right end (§7).
- **`tools/genlicenses`** (new, stdlib-only): runs
  `go list -deps -f '{{with .Module}}…{{end}}' ./cmd/dashboard` (the §9
  format, implemented with path/version/dir fields; the `{{with}}` guard
  skips the stdlib, which `go list` reports without a module — verified on
  the pinned toolchain), finds each module's LICENSE by globbing
  `{Dir}/LICENSE*` (recorded approach; the main module has none and is
  recorded as such), derives a license name from the file's first lines, and
  adds a Go-standard-library entry (`$(go env GOROOT)/LICENSE`) and every
  `web/static/vendor/*/LICENSE` (SortableJS 1.15.7 via a documented
  name/version map — recorded). Writes `internal/about/licenses.json`
  (gitignored), deterministically, no network beyond the module cache.
- **Generation wiring** (§9: "Both the Dockerfile and the test command run
  it before compiling"): `RUN go generate ./...` in the Dockerfile build
  stage before both builds; the compose test service copies `/src` to a
  writable `/tmp/src`, generates and tests there (§10's recorded reason);
  `build.sh lint` type-checks a generated copy the same way (the embed makes
  `go vet` fail on a bare checkout otherwise; the mount stays read-only and
  `tidy` remains the only command writing to the project).
- **Version injection**: both `go build` commands in the Dockerfile gain
  `-X github.com/sigurs/home-dashboard/internal/about.Version=$(cat
  VERSION)` (keeping `-trimpath`, `CGO_ENABLED=0`, `-s -w`).
- **README.md completed** (phase 6 started it with the MikroTik user):
  setup, config reference (keys + defaults from `config.example.yaml` and
  `internal/config`), `build.sh` usage (scan/smoke/all noted as planned —
  recorded), the MikroTik section kept, and a note on the generated
  licenses.json.

## Capabilities

### New Capabilities

- `about-licenses`: the `/about` page (version + license list, expandable
  without JavaScript, degrading gracefully) and the license generation that
  feeds it (what `licenses.json` contains and how it is produced).

### Modified Capabilities

- `dashboard-server`: the index top bar's about placeholder becomes a real
  ⓘ link to `/about` (the Index page requirement's wording).
- `build-pipeline`: the race-enabled test suite gains the
  copy-to-`/tmp/src` + `go generate` step (§10); a new requirement covers
  the Dockerfile's generate-before-build step, the `-ldflags -X` version
  injection into both binaries, and lint type-checking a generated copy.

## Impact

- New files: `internal/about/` (package + generate directive + tests),
  `tools/genlicenses/` (tool + test), `web/templates/about.html`.
- Changed files: `web/templates/index.html` (top bar link),
  `web/static/app.css` (about page styles, theme variables only),
  `cmd/dashboard/main.go` (`about.Register`), `Dockerfile`, `compose.yaml`
  (test service command), `build.sh` (lint), `README.md`, `NOTES.md`.
- `internal/about/licenses.json` stays generated + gitignored (never
  committed); app.js is untouched (149 lines); `go.mod` is unchanged — no
  new dependencies (§3), stdlib only.
- No behaviour removed: `/healthz`, links, checks, electricity, mikrotik
  panels and fragments stay as they are.