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
- 2026-12-13: Phase 2 (config, store, migrations, retention) implemented and its
  check passed: `build.sh lint`, `test` (config table tests + fresh-DB migration
  idempotency integration tests against the compose `db`), `image` (16 MiB, under
  30 MB), `up` with `db` healthy + compose healthcheck passing + `curl /healthz`
  → 200 + `down`. OpenSpec change `phase-02-config-store` ready for review and
  archive.
- 2026-12-14: Phase 3 (links, bookmarks, edit mode, reorder, export/import,
  search, seeding, security headers) implemented and its check passed:
  `build.sh lint`, `test` (CRUD, reorder within/across groups, `javascript:`
  rejection, cross-origin 403/same-origin OK, export→import round trip,
  seeding, index render), `image` (17 MiB, under 30 MB), `up` +
  `curl /` → 200 with seeded titles + cross-origin POST → 403 over HTTP +
  `down`. OpenSpec change `phase-03-links` ready for review and archive.
- 2026-12-14: Phase 4 (status checks: HTTP/TCP/SSH checkers, scheduler,
  status panel) implemented and its check passed: `build.sh lint`, `test`
  (httptest 200/500/404 + expect_status + slow→yellow, no-redirect, TLS cert
  expiry + skip-verify, pure 14-day classification with runtime offsets, TCP
  up/down, SSH banner/garbage/closed, uptime % + grouping from fixture rows,
  scheduler stops on cancel, index panel render), `image` (17 MiB, under
  30 MB), `up` + `curl /` → 200 with the checks panel showing both local
  checks up + `down`. OpenSpec change `phase-04-checks` ready for review and
  archive.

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

### Phase 2 (config and store)

- **Test-service networking (resolves the phase-1 note):** the compose test
  service is back on the project network (no `network_mode: host`) with
  `DATABASE_URL` pointing at `db`. `podman-compose --profile test run --rm
  test` honours `depends_on: condition: service_healthy` and starts `db` by
  itself, so one `./build.sh test` command is enough. The rootless netns
  "kill network process: permission denied" message did not appear in this
  run (the benign "input device is not a TTY" warning still does); if it
  reappears, tolerate it — exit code stays 0.
- **`config.compose.yaml` inlines the dummy password**
  (`postgres://postgres:dashboard@db:5432/postgres?sslmode=disable`) instead
  of `${DATABASE_URL}`: §0 allows dummy inline credentials in compose-local
  files, and it keeps the dashboard service free of environment plumbing.
  It carries only `listen`, `database_url` and `timezone`; the mockapi-pointing
  keys arrive in phases 5–6 when those fetchers exist.
- **The `-listen` flag is gone**; the config's `listen` key is the single
  source of truth (the flag was phase-1 scaffolding).
- **`healthcheck` subcommand pings the database** through the same config
  load (not an HTTP self-request): the distroless image has no curl or shell,
  and §6 defines health as the DB ping. It exits 0/1 and is what the compose
  healthcheck runs.
- **The migration runner owns `schema_migrations`** (`CREATE TABLE IF NOT
  EXISTS` + read max version + insert each version in the same transaction as
  its migration file), so a failed migration can never leave the version
  claiming it ran. §5 lists the table in the schema, but the runner must read
  the stored version before any file runs.
- **Migrations live in a root `migrations` package** (`//go:embed *.sql`,
  files sorted by their leading number; a file not named `NN_*.sql` is an
  error) — same `go:embed` precedent as the root `web` package.
- **`web.NewMux` takes a one-method `Pinger` interface** (`Ping(ctx) error`)
  so the health handler tests can fake a healthy/unhealthy database without a
  server; `*pgxpool.Pool` satisfies it. This is the only abstraction added.
- **Config duration fields are plain strings**, parsed in `validate()`:
  yaml/v4 cannot unmarshal `"10s"` into `time.Duration`, and string fields
  let validation errors name the offending key, check and value.
- **Retention** purges immediately on startup, then hourly, until the shared
  context is cancelled; `devices` is never deleted (§2 history).
- **Integration tests create a throwaway database per run** (pid-suffixed,
  created/dropped on the test server), so "fresh database" holds regardless
  of the `db-data` volume's state; they skip when `DATABASE_URL` is unset so
  a plain `go test` stays usable.
- **postgres:18-alpine data volume point is `/var/lib/postgresql`** (PGDATA
  lives under it in the 18 images); verified: the db service comes up healthy
  and the named volume survives `down`.
- **Dependencies verified:** `go.mod` direct requires are exactly
  `github.com/jackc/pgx/v5` v5.13.0 and `go.yaml.in/yaml/v4` v4.0.0 (§3);
  everything else in `go.sum` is pgx's own transitive graph.
- **`.gitignore` widened** from `.env` to `.env*` (with `!.env.example` kept)
  plus `*.key`, per the global agent instructions that arrived mid-phase.
- **gofmt fix ran as a one-off rw container** (`podman run -v $PWD:/src:rw
  … gofmt -w .`), the same mechanism `tidy` uses; `build.sh` itself gained no
  new read-write subcommand. Several new files were missing trailing
  newlines, which `gofmt -l` rejects.

### Phase 3 (links and bookmarks)

- **SortableJS vendored, not a Go module.** Source:
  `https://cdn.jsdelivr.net/npm/sortablejs@1.15.7/Sortable.min.js` and
  `https://raw.githubusercontent.com/SortableJS/Sortable/1.15.7/LICENSE`,
  saved as `web/static/vendor/sortable/sortable.min.js` + `LICENSE`. The
  version banner (`Sortable 1.15.7 - MIT`) is verified by a test
  (`TestVendoredSortableServed`). Vendoring is required anyway: the CSP is
  `script-src 'self'`, so a CDN would be blocked.
- **No `Store` interface (refines the design draft).** The links handlers
  take `*pgxpool.Pool` directly, like the rest of `internal/store`'s callers;
  the handler tests run against the real DB the compose test profile provides
  (the phase-2 throwaway-database pattern), so an interface would add
  boilerplate with no second implementation. Recorded in the change's
  design.md.
- **Store function names:** `ListBookmarkGroups`/`CreateBookmarkGroup`/…
  rather than the tasks.md shorthand `ListGroups`/`CreateGroup`/…, because
  `Group` alone is ambiguous next to `ShortLink` and the table is
  `bookmark_groups`.
- **Seed URLs (placeholders, §6):** short links ArgoCD
  `https://argo.example.com`, Notes `https://notes.example.com`, Chat
  `https://chat.example.com`; group "Examples" with Go `https://go.dev`,
  PostgreSQL `https://www.postgresql.org`, MDN
  `https://developer.mozilla.org`. `SeedIfEmpty` runs after `Migrate` and is
  a no-op once any of the three tables has rows.
- **Search fallback** (Enter with no local match):
  `https://www.google.com/search?q=` (PLAN.md allows choosing; recorded here
  per the open-choices note). "/" focuses the search box outside text fields.
- **About placeholder:** a disabled `<span class="icon-btn muted"
  aria-disabled>` with a tooltip; the real about page arrives in phase 8.
- **Delete/import confirmation:** `form[data-confirm]` + one delegated
  `window.confirm` listener in app.js. Inline `onsubmit` attributes would be
  blocked by the CSP (`script-src 'self'`).
- **Edit mode without JS:** a hidden checkbox drives CSS
  `body:has(#edit-toggle:checked) .edit-only { display: revert }`, so all
  add/edit/delete forms work with JavaScript off; app.js also toggles
  `body.editing` (Sortable hook). The rules live at the end of app.css so
  they win over the component `display` rules at equal specificity.
- **Icons (§6):** template func `faviconURL` falls back to
  `<scheme>://<host>/favicon.ico`; app.js's capture-phase `error` listener
  replaces still-failing `<img>`s with a first-letter badge coloured by
  `title.codePointAt(0) % 8` from theme variables (no colour literals outside
  `:root`, TestTheme still green).
- **app.js budget:** enforced by `TestAppJSSizeBudget` reading the embedded
  file (≤ 150 lines; currently 134).
- **Import accepts both shapes:** a raw JSON body (API/curl) answers with
  JSON, a form field `json` (the no-JS textarea) answers with the 303 PRG
  redirect. Every entry is validated before the replacing transaction, so an
  invalid import leaves the old data untouched (tested).
- **Cross-origin protection:** `http.CrossOriginProtection` (stdlib since Go
  1.25; verified in the pinned image, `net/http/csrf.go`) wraps every
  mutating route; `GET /api/export` stays unprotected (safe method).
  Verified end-to-end: cross-origin POST → 403, same-origin and
  header-less (curl) POSTs work.
- **Index moved to `internal/links`** (it needs DB data); `web.NewMux` keeps
  `/healthz` + `/static/` and gained `SecurityHeaders`
  (CSP `default-src 'self'; img-src * data:; style-src 'self';
  script-src 'self'`, `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: no-referrer`).
- **Vendored file renamed** `Sortable.min.js` → `sortable.min.js`: the
  template and tests reference the lowercase name and Linux is
  case-sensitive.
- **Top bar `[+]`** (§7): a `<label for="edit-toggle">` that turns on edit
  mode and reveals the add form. A label works without JavaScript (the
  checkbox drives CSS `:has`), so it degrades like the rest of the page.
- **Review fixes (orchestrator, before archive):**
  - Reorder and form handlers no longer leak database internals: only
    `ErrInvalidEntry` messages reach the client (400 / page banner); any
    other error is logged with `slog` and answered as a generic
    "internal error" / "database error". The store's unknown-id reorder
    error now wraps `ErrInvalidEntry` so it stays a 4xx (client's fault).
  - Import now trims titles/urls/descriptions/icon urls before inserting,
    matching the form path (an imported `" ArgoCD "` no longer stays padded).
  - The no-JS form import path is capped with `http.MaxBytesReader` at the
    same 4 MB as the raw-JSON path.
  - OpenSpec artifacts corrected to match the implementation (delete-confirm
    is a delegated `form[data-confirm]` listener, not an inline `onsubmit`;
    the icon badge uses `codePointAt(0) % 8` over eight classes, not
    `hashCode % 4` over four; task 3.1 no longer claims a `Store`
    interface).

### Phase 4 (status checks)

- **Slow threshold is a constant** (`checks.SlowThreshold = 1000 ms`), not a
  config key: §6 fixes the default and the config spec requires
  `config.example.yaml` to stay the exact §9 example. Classification is a
  pure function taking the threshold as a parameter, so tests can use a
  small value instead of sleeping past 1000 ms (the one slow-handler test
  sleeps 1050 ms to exercise the real default end to end).
- **HTTP redirects: none followed at all.** §6 only forbids following
  redirects to *other hosts*; `CheckRedirect` returning
  `http.ErrUseLastResponse` is the simplest compliant option and 3xx is
  already inside the healthy 200–399 range, so nothing is lost. Tested: a
  302 to another httptest server leaves the other server uncontacted.
- **Certificate expiry from `resp.TLS.PeerCertificates[0].NotAfter`** — the
  TLS connection state the client already handshook; no extra connection.
- **SSH checker never authenticates**: dial, `SetReadDeadline` from the
  check's timeout (a raw `net.Conn` does not observe context cancellation),
  read one line, healthy = starts with `SSH-`.
- **Scheduler**: `checks.Start(ctx, pool, cfg.Checks)` after the retention
  job in `main.go`; one goroutine per check, fires immediately then every
  interval; each checker applies its own timeout (HTTP via
  `context.WithTimeout`, TCP/SSH via dial timeout + read deadline); one
  `check_results` row and one log line per run (Info when up, Warn with the
  error when down).
- **Panel data**: `checks.PanelData(ctx, pool, checks)` composes the new
  store functions (`InsertCheckResult`, `LatestCheckResults`, `Uptime24h`);
  ungrouped checks render first (heading-less), groups follow in config
  order; a check without rows yet renders an unknown (grey) dot. The links
  index handler logs a PanelData error and renders the configured checks as
  unknown dots via `checks.UnknownPanel` instead of failing the page.
- **Sparkline deferred**: the phase-7 latency sparkline is NOT built; the
  template marks the row's free slot with a comment.
- **Compose checks**: `config.compose.yaml` checks `db:5432` over tcp and
  the dashboard's own `/healthz` over http (with `expect_status: 200`),
  both group `local` — they exercise the tcp and http checkers and stay up,
  so `./build.sh up` remains healthy. The http self-check fails its very
  first run (the listener may not be up yet) and recovers on the next tick;
  observed live: uptime 50% shortly after start. mockapi does not exist
  until phase 6, so no check points at it. `config.example.yaml` unchanged.
- **Placeholder text** now reads "Electricity, internet, wifi and router
  panels arrive in later phases."
- **Review fixes (orchestrator, before archive):**
  - The panel's DB-error degradation now really renders unknown dots:
    `checks.UnknownPanel` (shared `panelFrom` builder) replaces the previous
    silent nil, which had rendered "No checks configured."
  - Added the 500-status test case the spec/task claimed, plus hung-target
    timeout tests (HTTP handler that never answers in time; SSH listener
    that accepts silently and hits the read deadline).
  - `checkHTTP` now calls `client.CloseIdleConnections()` so a per-run
    transport does not linger keep-alive sockets.
  - design.md/NOTES.md corrected: each checker applies its own timeout; the
    scheduler only parses and passes it.

## Proposed

- (dependencies the plan does not allow; with the workaround used)

## Blocked

- (none yet)

## Out of scope ideas

- login, Wake-on-LAN, notifications, per-client traffic, ping (ICMP) checks (PLAN.md §1).

## Owner must check by hand

- (filled at end of run)