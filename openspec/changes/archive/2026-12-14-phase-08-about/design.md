# Design: phase-08-about

## Context

PLAN.md §9 "About page" is the source of truth: `/about` linked from an ⓘ
icon at the right end of the top bar; version read from `VERSION` at build
time and injected with `-ldflags "-X
github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)"`,
starting at 0.1.0; `tools/genlicenses` runs
`go list -deps -f '{{with .Module}}…{{end}}' ./cmd/dashboard`, records each
module's path, version, license name (from the first lines of its LICENSE
file) and full text, plus the Go standard library and every
`web/static/vendor/*/LICENSE`, and writes `internal/about/licenses.json`;
`go generate ./...` runs the tool and both the Dockerfile and the test
command run it before compiling; the page lists each license with the full
text expanding on click. §4 fixes the layout (`internal/about/` holds the
version and the generated, gitignored `licenses.json`; `tools/genlicenses/`
holds the generator). §11 row 8 and §10 smoke check 5 are the acceptance
checks. The top bar carries the phase-3 disabled ⓘ placeholder; the
Dockerfile currently builds with `-ldflags "-s -w"` only (phase-1 note);
app.js is at its 149-line budget.

## Goals / Non-Goals

**Goals:** `/about` with version + expandable license list; `internal/about`
package (ldflags target + embedded licenses + handler); `tools/genlicenses`
(stdlib-only, deterministic, offline beyond the module cache); generation
wired into the Dockerfile, the compose test service and `build.sh lint`;
version injection into both image builds; top-bar ⓘ link; README completed
(setup, MikroTik user kept, config reference, `build.sh` usage); tests per
§11 row 8 + smoke check 5 that run without a database.

**Non-Goals:** no new Go dependencies (§3) — everything is stdlib; no
JavaScript (app.js stays at 149 lines); no network calls in the generator;
no license-text fetching from the internet (module caches and the toolchain
already carry every LICENSE file); no changes to any existing route's
behaviour.

## Decisions

### licenses.json: go:embed, not a runtime read (recorded)

§9 says generation runs "before compiling" — the file is a build input, so
`internal/about` embeds it (`//go:embed licenses.json`). Consequences, all
handled:

- Compiling `internal/about` REQUIRES the generated file
  (`pattern licenses.json: no matching files found` — verified on the pinned
  toolchain). Every compile path therefore generates first: the Dockerfile
  (`RUN go generate ./...` before both builds), the compose test service
  (copies `/src` to a writable `/tmp/src`, generates, tests there — §10's
  stated reason for the copy), and `build.sh lint` (`go vet` type-checks, so
  it runs against a generated copy the same way; the project mount stays
  read-only and `tidy` remains the only writer to the project). `go generate
  ./...` itself does NOT need the file (package loading does not type-check —
  verified), so the Dockerfile's generate step works on a bare checkout.
- A runtime read would need the file inside the distroless image or a
  path contract between the test binary (cwd = package dir) and the server
  (cwd = `/`) — two different lookup rules for one file. The embed keeps the
  licenses and the binary in lockstep and needs no image change beyond the
  generate step.
- Graceful degradation covers the reachable failure modes: an EMPTY or
  MALFORMED embedded file parses to nothing and the page renders 200 with
  the version and "licenses unavailable" (a missing file is not reachable
  at runtime under the embed — it fails the compile instead, which the
  generate-first wiring prevents).

### Version and its fallback (recorded)

`var Version string` is the bare `-ldflags -X` target (§9's exact path). The
page renders it through a `displayVersion()` helper that returns `dev` when
the variable is empty — the honest label for a binary built without the
injection (plain `go run`/`go test`, where ldflags never run). Tests set the
variable directly to cover both branches; the 0.1.0 proof comes from the
phase check (the running image's page), not a unit test.

### Handler location and the page (recorded)

The handler lives in `internal/about` (`Register(mux *http.ServeMux)` adding
`GET /about`), mirroring `links.Register`: the page needs neither the
database nor the config, so the package has no TestMain skip and its tests
run under any `go test`. `cmd/dashboard/main.go` calls `about.Register(mux)`
next to `links.Register`. The template is `web/templates/about.html`
(`{{define "about"}}`), parsed on its own
(`ParseFS(web.FS, "templates/about.html")`) — it also joins the `templates/*.html`
set links parses, harmlessly (a new named template, no conflict). Expand/
collapse is `<details>/<summary>`: zero JS (§7 ethos), html/template escapes
module names and license text (the text is generated but not trusted input).
The top bar's placeholder `<span>` becomes
`<a href="/about" class="icon-btn" title="About">ⓘ</a>`; CSS additions
(license list styling) use only theme variables — `TestTheme` stays green.

### tools/genlicenses (recorded details)

- **Discovery:** `go list -deps -f` with the §9 format implemented as
  `{{with .Module}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}`
  — verified on go1.27.5: stdlib packages have no `.Module` (the `{{with}}`
  guard skips them, matching the plan's elision), the main module appears
  with an empty version and the repo `Dir`, every dependency module appears
  once per package (deduplicated by path). The tool runs with `cmd.Dir` set
  to the repo root, found via `go env GOMOD` (go generate executes the
  directive's command from the package directory, `internal/about/`, not the
  root).
- **LICENSE discovery:** glob `{Dir}/LICENSE*`, first sorted match wins
  (modules name the file LICENSE, LICENSE.txt, LICENSE.md, …; verified: all
  seven dependency modules carry a plain `LICENSE`). The main module has
  none → recorded with an empty license name/text and rendered as "no
  license file" (§11 row 8 wants every module of `go list -m all` in the
  binary listed, and the main module is one).
- **License name:** heuristic over the first lines (MIT License → MIT;
  Apache License (+ "Version 2.0") → Apache-2.0; GPL / MPL variants; the
  "Redistribution and use in source and binary forms" wording → BSD-3-Clause,
  which is how the Go authors' file and the x/ modules present), falling
  back to the first non-empty line capped at 80 chars. Covers every license
  in the current graph (verified against the real files).
- **Stdlib entry:** module "Go standard library", version
  `runtime.Version()` (the tool runs on the same toolchain that builds the
  binary), name BSD-3-Clause, text from `$(go env GOROOT)/LICENSE`.
- **Vendor entries:** glob `web/static/vendor/*/LICENSE`. The display name
  and version come from a documented one-entry map (`sortable` →
  `SortableJS` 1.15.7, the §3 pin): the directory name ("sortable") and the
  LICENSE ("Copyright (c) 2019 All contributors to Sortable") carry neither,
  and parsing the minified JS banner was rejected as fragile. Unknown vendor
  directories fall back to their directory name with no version.
- **Determinism:** modules sorted by path, vendor entries by directory,
  `json.MarshalIndent` + trailing newline. No network: `go list` reads the
  module cache (warm in every build path), the tool makes no HTTP calls.
- The generator's `License` struct mirrors `internal/about.License` (same
  JSON tags) rather than importing it — `tools/` stays a standalone command.

### Build wiring

- **Dockerfile:** `RUN go generate ./...` after `COPY . .`, before both
  builds; both builds gain `-X
  github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)`
  inside the existing `-ldflags "-s -w …"` (the mockapi binary does not
  import `internal/about`; `-X` on an unlinked symbol is ignored, and the
  task asks for both commands). `-trimpath` and `CGO_ENABLED=0` stay.
- **compose test service:**
  `command: bash -c 'cp -a /src /tmp/src && cd /tmp/src && go generate ./...
  && go test -race -count=1 ./...'` — §10 line 340 verbatim in spirit; the
  ro mount, GOCACHE/GOMODCACHE volumes, `DATABASE_URL` and the `db`
  dependency are untouched.
- **build.sh lint:** `gofmt -l` still runs on the read-only mount (no
  compile); the copy + `go generate` + `go vet` happen in `/tmp/src`.

### Tests

- `internal/about` (no DB, no skip): `/about` → 200 with app name + version;
  `displayVersion` table (`""` → `dev`, set → value); template degradation
  (empty licenses → "licenses unavailable", version still shown); the
  generated-list assertions — `github.com/jackc/pgx/v5`, `SortableJS` and
  `<details>` markup present when licenses loaded (they always are under
  `./build.sh test`, which generates first; a skip-guard keeps the test
  honest if a stub ever embeds an empty list).
- `tools/genlicenses` (test container): `collect` from the repo root — pgx
  + SortableJS + stdlib + main module present, entries sorted, pgx text
  non-empty, and two runs byte-identical (determinism).
- `internal/links`: `TestIndexPage` gains `href="/about"` (placeholder gone).
- app.js budget test stays green at 149 lines (no JS added).

## Risks / Trade-offs

- **Embed vs bare `go build`:** a plain `go build ./...` outside the
  generate-first paths fails until `go generate ./...` has run. Accepted:
  §0 mandates container-only builds through `build.sh`, and every path
  there generates first (lint/test/image/up). The alternative (runtime read)
  trades this for a worse dual-path lookup story.
- **Vendor name map:** one hardcoded entry in the generator. Accepted over
  banner-parsing; §3 pins the version, and the vendored-file version test
  (`TestVendoredSortableServed`) already guards the JS side.
- **License-name heuristic:** generic files fall back to their first line.
  Accepted — every license in the graph is covered (verified), and the full
  text is always shown regardless of the name.