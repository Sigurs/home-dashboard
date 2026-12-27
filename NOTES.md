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
- 2026-12-14: Phase 5 (electricity: fetcher, store, panel and chart)
  implemented and its check passed: `build.sh lint`, `test` (parse fixture
  with winter/summer offsets, VAT/margin maths 2 vs 3 decimals,
  classification boundaries + always-present labels, cheapest 1h/3h windows +
  short-data "—" + gap-not-bridged, DST days 92/100 slots generated from
  code, upsert idempotency + failed-fetch-keeps-data against the real DB,
  stale rule, well-formed SVG incl. empty), `image` (17 MiB, under 30 MB),
  `up` + `curl /` → 200 with the electricity panel showing "No data."
  (mockapi arrives in phase 6; the failed fetch logs one Warn line and the
  page stays healthy) + `down`. Also fixed a phase-4 test flake surfaced by
  the added test load (see Decisions). OpenSpec change
  `phase-05-electricity` ready for review and archive. Review verdict PASS;
  the orchestrator fixed the minor findings before archiving (see Decisions).
- 2026-12-14: Owner requirement recorded: the search box's web-search
  fallback (PLAN.md line 48: Enter opens the first match "or else a web
  search") must use the owner's SearXNG instance (`SEARXNG_URL` env var,
  supplied via `.env.local`, never read into the repo). Approved behaviour
  when the URL is unset: Enter-with-no-match does nothing (no third-party
  requests). To be implemented as OpenSpec change `phase-05b-searxng-search`
  after phase 5 is archived.
- 2026-12-14: Phase 05b (SearXNG search fallback) implemented and its check
  passed: `build.sh lint`, `test` (new config tests: websearch_url parses,
  unset → "", `${SEARXNG_URL}` expansion end-to-end via `t.Setenv`, non-http
  schemes rejected; new index-render tests: the search input carries
  `data-websearch` when configured and empty when not; app.js budget test
  still green at 139 lines), `image` (17 MiB, under 30 MB), `up` with no
  `SEARXNG_URL` → `/` 200 + `data-websearch=""`, then `up` with
  `SEARXNG_URL=http://127.0.0.1:9` exported (dummy, never contacted — the
  URL is only rendered into the page) → `data-websearch="http://127.0.0.1:9"`
  rendered, then `down` clean. OpenSpec change `phase-05b-searxng-search`
  ready for review and archive.
- 2026-12-14: Phase 6 (MikroTik: REST client, poller, mockapi, four panels,
  new devices) implemented and its check passed: `build.sh lint`, `test`
  (rate maths incl. counter-reset skip + retained last good rate, lease
  join / name resolution / sort / count, new-device rule + ack flow 303 /
  cross-origin 403 / unknown 404 / bad format 400, unreachable router keeps
  the page at 200 with the remembered error, public IP + health parsing incl.
  raw byte-string memory and the variable temperature name, mockapi
  electricity endpoint parses with the phase-5 fetcher + counters rise
  between reads, one wan_samples minute row with the running average,
  migration 002 + devices.address), `image` (dashboard 18 MiB + mockapi
  10 MiB, both under 30 MB), `up` → `/` 200 with all four panels populated
  from mockapi (rates ≈100.0/10.0 Mbit/s, public IP, wifi table sorted with
  count, health with temperature, 3 new devices), curl same-origin ack →
  303 and the device leaves the list, evil Origin → 403, `/healthz` 200 →
  `down` clean. OpenSpec change `phase-06-mikrotik` ready for review and
  archive.
- 2026-12-14: Phase 7 (charts, tiles, fragment refresh) implemented and its
  check passed: `build.sh lint`, `test` (WAN area + sparkline builders
  well-formed / empty-data / finite-coordinates, `WanSamplesSince` +
  `RecentCheckLatencies` window and per-check cap against the real DB,
  panel sparkline presence, tiles unit tests incl. every degradation state,
  all seven fragments 200 + electricity "c/kWh" + unknown 404, index
  `data-refresh`/`data-fragment` rendering, app.js budget green at 149
  lines, no regressions), `image` (dashboard 18 MiB + mockapi 10 MiB, both
  under 30 MB), `up` → `/` 200 with the tiles row (5.78 c/kWh normal,
  ↓ 100.0 ↑ 10.0 Mbit/s, 1/2 up, 3 wifi clients), the WAN area chart drawn
  (two minute buckets existed after ~1 min of polling), 2 sparklines, all
  seven `/fragment/<name>` 200 + `/fragment/nope` 404 + electricity
  fragment containing "c/kWh" + `/healthz` 200 → `down` clean. Refresh loop
  demonstrated: the internet fragment's time-based chart x-coordinate moved
  (685.97 → 685.85) and a check's latency changed (1 ms → 0 ms) between two
  fetches ~15 s / ~32 s apart. OpenSpec change `phase-07-charts` ready for
  review and archive.
- 2026-12-14: Phase 8 (about page and license generation) implemented and its
  check passed: `build.sh lint` (the writable-copy + `go generate` + `go vet`
  pattern — vet now type-checks a tree with the generated licenses.json),
  `test` (about page 200 with app name + version, the `dev`-fallback table,
  template degradation "licenses unavailable", license-text escaping, the
  generated list containing pgx + SortableJS + `<details>` — all without a
  database, zero skips; genlicenses collect + determinism tests; the index
  asserts `href="/about"` and the placeholder gone; app.js budget still green
  at 149 lines), `image` (dashboard 18 MiB + mockapi 10 MiB, both under
  30 MB; the build stage runs `go generate` and injects the version via
  `-ldflags -X`), `up` → `/` 200 with the ⓘ top-bar link (placeholder text
  gone), `/about` 200 showing **0.1.0** (proving the ldflags injection, not
  the `dev` fallback) and listing `github.com/jackc/pgx/v5`, `SortableJS`
  and the Go standard library — 10 `<details>` entries, the main module as
  "no license file" — `/healthz` 200 → `down` clean. OpenSpec change
  `phase-08-about` ready for review and archive.
- 2026-12-14: Phase 9 (hardening and wrap-up) implemented and its check
  passed: `build.sh` gained `scan` (Trivy 0.77.0 pinned by the §3 digest,
  container only — `trivy fs` on the read-only project with the DB cache
  in the named volume `trivy-db`, then `podman save` + `trivy image
  --input` for both images, no socket, `timeout 600`, exit 1 on
  CRITICAL/HIGH), `smoke` (up → `/healthz` wait → the five §10 checks
  with curl → down via an EXIT trap, PASS/FAIL per check) and `all`
  (lint test image scan smoke). `./build.sh all` passed end to end:
  lint green, all 10 test packages `ok` under `-race`, images 18 MiB +
  10 MiB (both under 30 MB), **Trivy found zero CRITICAL/HIGH issues and
  zero secrets on all three targets** (so no `.trivyignore`, no CVE
  record needed — see Decisions), and all five smoke checks PASS with
  the stack left down. `lint` and `test` re-ran green afterwards.
  README's build.sh table and build.sh's usage text document the three
  new commands. NOTES.md finalized (Status/Decisions/Blocked/Proposed +
  "Owner must check by hand"). OpenSpec change `phase-09-hardening`
  ready for review and archive.
- 2026-12-16: Owner UI round — new-devices IPs blurred by default (same
  `data-reveal` mechanism as the MACs; the "—" placeholder stays visible
  since there is nothing to hide) and the top-bar short-link pills are
  clickable on their whole area via a stretched-link `::after` overlay
  (pure CSS; the overlay becomes click-through in edit mode so the drag
  handle, ✎ and 🗑 keep working). `./build.sh test` + `lint` green,
  redeployed; served bytes confirmed (`/fragment/devices` carries
  `data-reveal` on both MAC and IP, app.css carries the overlay rules).
  Owner click-through pending. Still open: status checks editable in the
  web UI (checks are config-file-driven; needs a DB-backed design —
  awaiting the owner's decision on the approach).
- 2026-12-16: OpenSpec change `db-backed-checks` applied: checks moved
  from config into the DB (migration `004_checks.sql`, column `grp`),
  YAML seeds insert-only by name at startup, the scheduler is now a
  reconciler (reload channel + 60 s safety ticker), the panel reads the
  DB with a config fallback, and the checks panel gained edit-mode CRUD
  (add form, ✎ popover, 🗑, drag-reorder via `/api/checks/order`,
  fragment swap paused in edit mode; app.js 236/250). `./build.sh test`
  (-race) and `lint` green; redeployed against the owner's live DB.
  Live verification: migration 004 applied; "Dashboard" seeded with its
  pre-existing history (99.9% uptime); cross-origin POST → 403; a
  probe check added → reconciler ran it immediately → deleted, all
  without a restart. Incident + recovery: the probe delete first hit
  Dashboard (ungrouped checks render above grouped ones, so the id
  lookup grabbed the wrong row); Dashboard was recreated from
  `config.deploy.yaml` and its history reattached — a live proof of the
  name-keyed result design. Browser-side confirmation (drag persisting
  after reload, ✎ popover surviving the 30 s fragment cycle) is the
  owner's click-through; tasks 5.2's manual half stays open for that.
- 2026-12-16: Owner UI tweak: link underlining removed entirely (the
  hover/focus underline went too — cyan colour change plus the browser's
  default focus outline remain as the affordances). Deployed and synced
  to the PR branch.
- 2026-12-16: Git state note: the checkout is on `ci/publish-arm64`
  (parallel session's CI work + the UI-fix commit `f4e51b6`);
  `add-todos` was already archived on branch `chore/archive-add-todos`
  by the parallel session, so it was not re-archived here. PR slicing
  is the owner's call — nothing was pushed.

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
  `Referrer-Policy: same-origin`).
- **Vendored file renamed** `Sortable.min.js` → `sortable.min.js`: the
  template and tests reference the lowercase name and Linux is
  case-sensitive.
- **Top bar `[+]`** (§7): a `<label for="edit-toggle">` that turned on edit
  mode and revealed the add form. Removed by `fix-form-input-loss`: the ✎
  button does the same. The short-link list has its own + in edit mode.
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

### Phase 5 (electricity)

- **Stale interpretation (§6 is ambiguous; simplest sensible one chosen):**
  the panel is stale ⟺ the latest stored slot's end (`starts_at` + 15 min) is
  at or before `now + 2 h` — price coverage is about to run out or has run
  out. A successful fetch extends coverage into tomorrow, so a healthy
  fetcher is never stale; the indicator's tooltip says the fetcher may be
  failing. No rows in the panel's today→tomorrow query window (e.g. a
  fetcher dead for more than a day — the chart could not render anyway)
  renders "no data" rather than "stale". Pure function
  `electricity.IsStale(latestSlotEndsAt, now)`; the 2 h window is a constant.
- **Classification labels:** the §6 classes render as the text labels
  "cheap" (green), "normal" (yellow), "expensive" (red), "negative" (cyan);
  the class name IS the label (`Class.Label()`), and a test enforces every
  class carries a non-empty one next to its colour. Negative is checked
  first, so a negative price is always cyan even below `cheap_below`.
- **Classification boundaries are inclusive:** "at/below `cheap_below`" is
  cheap (≤), "at/above `expensive_above`" is expensive (≥) — §6 does not say
  which side the thresholds fall on; the task wording settles it.
- **Cheapest-window short-data choice:** a duration with no full contiguous
  run of 15-minute slots inside the next 24 h renders "—" — the panel never
  invents a partial window. Runs must be contiguous in absolute time (a gap
  in the data is never bridged); ties keep the earliest run. Current price =
  the slot containing now; a data gap shows "—" and the stale indicator
  explains it.
- **SVG helper location (§4):** `internal/web/svg.go` — a single `SVGDoc(width,
  height, body)` wrapper producing a responsive `<svg viewBox>` around
  caller-built, numbers-only geometry (documented: the result is
  `template.HTML`, so the body must never contain user text). The electricity
  bar chart itself lives in `internal/electricity/panel.go` (its colours,
  baseline and markers are price-specific); phase 7's WAN area chart and
  latency sparkline reuse `SVGDoc`. No phase-7 charts built now.
- **`links.Register` signature change:** third parameter is now
  `*config.Config` instead of `[]config.Check` — the index needs the
  electricity settings and timezone too, and phase 6 will need the MikroTik
  config; one signature now instead of one per phase.
- **Compose electricity URL:** `http://mockapi:8081/TodayAndDayForward`, the
  phase-6 mockapi target (§10). Until phase 6 adds that service the fetch
  fails harmlessly (a logged DNS error every 30 min, cached data untouched)
  and the panel shows "no data", so `./build.sh up` stays healthy. The real
  api.spot-hinta.fi is not used for local testing (§2).
- **`_ "time/tzdata"` imported by `internal/electricity`** so
  `Europe/Helsinki` resolves in the distroless runtime image (no system
  zoneinfo) and in the test binaries; stdlib only, no new dependencies.
- **Displayed price computed in Go, not stored:** `electricity_prices` keeps
  `PriceNoTax` ×1000 (EUR/MWh, no VAT); the panel computes
  `price_eur_kwh × (1 + vat_percent/100) × 100 + margin_c_per_kwh` so a
  config change re-prices the whole history. The API's `PriceWithTax` is
  ignored.
- **DST fixtures generated from code** (§0: no literal timestamps): a test
  helper starts at local midnight in Europe/Helsinki and advances 15 minutes
  until the next local midnight, so the 96/92/100 slot counts fall out of
  the calendar; the parse fixture's `DateTime` strings are formatted from
  `time.Time` at runtime, with winter (+02:00) and summer (+03:00) offsets to
  prove instants survive the offset notation.
- **One panel query:** `store.PricesBetween` over `[today 00:00, today+2d
  00:00)` in the display timezone covers the chart, today's stats and the
  24 h windows in one round trip; `PanelData` slices it in Go.
- **Chart is index-based** (equal-width bars, one per slot): slots are
  exactly 15 minutes apart in absolute time, so index and time layout agree
  — including on the fall-back day, where a wall-clock hour repeats but the
  instants stay distinct and ordered. Negative bars grow below a zero
  baseline; bar colours come from CSS classes (`.bar.cheap { fill:
  var(--green) }` …) because SVG `fill` attributes cannot use `var()`; no
  colour literals outside `:root` (TestTheme green).
- **Placeholder text** now reads "Internet, wifi and router panels arrive in
  later phases." (electricity moved from the promise to the page).
- **Phase-4 test flake fixed** (surfaced by the extra parallel DB load of
  the phase-5 tests): `TestSchedulerRunsAndStopsOnCancel` counted results a
  fixed 150 ms after `cancel()`, but a check run already in flight commits
  its result shortly after cancellation (the insert started with a live
  context) — it grew 6→7, one row, not the ~6 a live scheduler would add.
  The test now waits for the counts to settle (poll until stable, then a
  final 300 ms quiet window) before asserting no new results; verified with
  `-count=5`. No production code changed.
- **Review fixes (orchestrator, before archive; verdict was PASS):**
  - DB tests now skip cleanly without `DATABASE_URL` instead of panicking on
    the nil pool: a `requireDB(t)` guard in `internal/electricity` and
    `internal/checks` (the flaw was inherited by both from the same
    TestMain pattern; `internal/links` already behaved correctly).
  - The electricity fetcher no longer uses `http.DefaultClient` (which
    follows redirects): a client with `CheckRedirect: ErrUseLastResponse`
    strictly GETs only the configured URL, matching the phase-4 checkers.
  - NOTES stale-rule wording corrected: "no data" applies when the
    panel's today→tomorrow query window has no rows (a fetcher dead for
    over a day), not only when the table is empty.
  - Accepted as-is (reviewer's own precedent analysis): synthetic clock
    hours in pure-function test anchors (e.g. `time.Date(2026, 6, 15, 12, …)`)
    carry no real-world time information, matching the pattern already
    committed in phase 4 and in PLAN.md §6 itself.

### Phase 05b (SearXNG search fallback)

- **Key name: `websearch_url`** (top level, snake_case like `database_url`
  and `base_url`). Optional, no default: empty/unset means "no web search".
- **`os.ExpandEnv` unset-var behaviour verified, not assumed**: Go's
  `os.ExpandEnv` replaces references to unset variables with the empty
  string; `internal/config.Load` already documents this and
  `TestLoadEnvExpansion` proves it for `DATABASE_URL`, and the new
  `TestLoadWebSearchURL` drives `websearch_url: "${SEARXNG_URL}"` end to
  end with the variable set (via `t.Setenv`) and unset. So
  `websearch_url: "${SEARXNG_URL}"` is valid in every case: the URL when
  set, "" when not.
- **Validation:** a NON-empty `websearch_url` must parse and be http/https
  with a host — the phase-3 `store.ValidateEntry` idea, kept as a small
  inline check in `config.validate` (config must not import store). A
  `javascript:` URL or a scheme-less typo fails startup naming the key and
  the value, so it can never reach the page as a script URL.
- **§9-example deviation (owner-approved):** `config.example.yaml` gains
  one optional line, `websearch_url: "${SEARXNG_URL}"` with a comment, so
  it is no longer the exact PLAN.md §9 example. PLAN.md itself is not
  edited (the orchestrator handles that conversation). `TestExampleConfig`
  still passes with only the two secret variables set — the unset
  `SEARXNG_URL` expands to "" (valid). `.env.example` is unchanged:
  `SEARXNG_URL` is not a secret.
- **Rendering:** `pageData.WebSearchURL` → `data-websearch="{{…}}"` on the
  search input, always rendered (empty attribute when unset). html/template
  does the attribute escaping; nothing is injected into a JS string.
- **New-tab mechanism: `window.open(url, "_blank", "noopener")`** (the
  feature-string form), chosen over synthesizing an
  `<a target=_blank rel=noopener>` click: one line, no DOM churn, and the
  new tab gets no `window.opener`. app.js trims trailing "/" from the base
  so both `https://searx.example.com` and `…/` work; the query is
  `encodeURIComponent`ed. Enter with no match and an empty base does
  NOTHING (owner rule: no third-party requests).
- **app.js budget:** 139 lines after the change (was 134), still ≤ 150
  (`TestAppJSSizeBudget`).
- **Local-testing plumbing:** `config.compose.yaml` sets
  `websearch_url: "${SEARXNG_URL}"` and the compose `dashboard` service
  passes `SEARXNG_URL: ${SEARXNG_URL:-}` through from the host environment
  (compose interpolates at parse time; unset → empty). This lets
  `./build.sh up` exercise both paths without ever reading `.env.local`
  (podman-compose only auto-reads `.env`, which does not exist here). The
  value is only rendered into the page — nothing server-side fetches it.

### Phase 6 (MikroTik)

- **Field reference wins over PLAN.md.** `/tmp/opencode/mikrotik-rest-fields.md`
  (verified against a real RouterOS 7) corrects the plan's guesses; every
  correction is applied in `internal/mikrotik/client.go` and covered by
  tests:
  - `/rest/system/resource` values are ALL strings, memory as raw
    byte-count strings ("687116288"), not the plan's "123.4Mi" form — the
    panel renders them human-readable (`formatBytes`).
  - DHCP dynamic leases carry the assigned IP in `active-address`; only
    static leases set `address`. `Lease.AddressForDisplay` tries `address`
    first, then `active-address`.
  - The health menu is a `{name, value, type}` list and the temperature
    entry's NAME varies by device (`temperature`, `cpu-temperature`,
    `board-temperatureN`, …) — matched by `strings.Contains(lower(name),
    "temperature")`, never a fixed name; absent → the row is omitted. Some
    boards answer a single object instead of a list — decoded to no entries.
  - Registration-table signal fields differ per `wifi_source`: `signal`
    (wifi), `signal-strength` (wireless — parsed defensively: plain dBm or a
    composite object with `strength`), `tx-signal`/`rx-signal` (capsman).
    Recorded choice: capsman uses **rx-signal** (the signal of the frames
    the client sends toward the AP).
  - Interface/address replies are arrays; every REST value is a string, but
    counters accept JSON numbers too (`flexInt`) since the reference shows
    both.
- **wan_samples bucketing** (recorded): the bucket key is
  `sampledAt.UTC().Truncate(time.Minute)`; every cycle with a valid rate
  upserts the current minute's row as the RUNNING AVERAGE of the rates seen
  in it (sum/count under the poller mutex). One row per minute, deterministic,
  testable without a controlled clock. Retention (phase 2) already prunes it.
- **Counter reset** (recorded): a counter that went DOWN skips the sample —
  no row, no negative rate — and the last good rate is RETAINED in memory
  for the live display; the baseline still updates, so the next cycle rates
  again. First cycle only establishes the baseline (rates show "—").
- **`devices.address` via migration 002** (`ALTER TABLE devices ADD COLUMN
  address text`): the §5 schema has no address column but the new-devices
  panel shows one; additive, harmless if rolled back. Migration version is
  now 2; `TestMigrateFreshAndIdempotent` updated accordingly.
- **Device upsert never clobbers**: `INSERT … ON CONFLICT (mac) DO UPDATE`
  touches only `last_seen`, `hostname` and `address` (COALESCE over NULLIF,
  so empty lease fields keep stored values); `acknowledged` and `first_seen`
  are never written by an upsert. MACs are normalized (trim + lowercase) on
  the way in, so joins and the ack route are case-insensitive.
- **New device rule**: `NOT acknowledged AND first_seen > now() - 7 days`
  (PLAN.md §6), newest first.
- **Ack route**: `POST /api/devices/{mac}/ack`, wrapped in the existing
  `http.CrossOriginProtection` (cross-origin → 403), MAC format validated
  (bad → 400), unknown MAC → 404, success → 303 PRG to `/`. A plain HTML
  form — no JS, app.js stays at 139 lines (budget test green).
- **Unreachable router degrades**: the poller keeps the last error in memory;
  the four panels show "router unreachable" with it while the rest of the
  page renders 200. Only a panel DATABASE failure returns an error (logged,
  panels render "Router data unavailable."). `links.Register` gained a
  fourth parameter `*mikrotik.Poller` (the phase-5 note: one signature that
  evolves per phase); nil = the poller never started.
- **Fixtures package as single source of truth**: `internal/mikrotik/fixtures`
  is a library (cmd packages are not importable), served by `cmd/mockapi`
  in compose AND by `httptest` in the tests. WAN byte counters rise with
  `time.Since(handler start)` at fixed rates (rx 100 Mbit/s, tx 10 Mbit/s)
  so rates move between polls; prices are generated at request time around
  "today" in Europe/Helsinki (192 × 15-min slots, sinusoidal, RFC3339 with
  real offsets) — no committed wall-clock literals (§0). Public IP is
  TEST-NET-3 (203.0.113.42). Query filters (`name`, `interface`) are
  accepted but not enforced (recorded: keeps the double small).
- **mockapi auth** (recorded): ANY credentials are accepted as long as a
  Basic auth header is PRESENT (401 + `WWW-Authenticate` otherwise) — proves
  the client sends the header while the double stays credential-free.
  `config.compose.yaml` uses the dummy pair `dashboard`/`dummy`; the service
  has no published port (compose network only).
- **compose poll interval "5s"** (recorded): short so the local demo shows
  moving rates; the real default stays 10s.
- **TLS config order**: `ca_file` WINS when both it and
  `insecure_skip_verify` are set (an explicit CA is the more specific
  intent); the CA pool is system roots PLUS the file.
- **Uptime formatting**: the raw RouterOS duration ("1d7h44m20s") renders
  "1d 7h 44m" — seconds dropped once days/weeks are present; unparseable →
  shown as-is. Pure function, table-tested.
- **README started** with the MikroTik read-only-user section (the two
  RouterOS commands from PLAN.md §6, marked "check against the docs");
  phase 8 covers the rest (setup, config reference, build.sh usage).
- **Review fixes (orchestrator, before archive; verdict was PASS):**
  - Corrected the OpenSpec artifacts to match the shipped code: the
    `PanelData` signature is `(ctx, pool, poller)` — cfg rides on the
    poller — not `(ctx, pool, poller, cfg)` (design.md, proposal.md,
    tasks.md 5.1); and the device-upsert SQL snippet now shows the real
    `address = COALESCE(NULLIF(EXCLUDED.address,''), devices.address)`
    (the old `address = EXCLUDED.address` would have clobbered a stored
    address with NULL on an empty lease).
  - Added `TestSignalText`, a table test of the pure signal renderer covering
    every shape the field reference allows — plain string, bare number, and
    the RouterOS 7.26 wireless composite `{"strength":…,"rate":…}` object
    (the branch a real 7.26 router hits, previously only reachable via the
    fixtures' plain-string shape). The lower-value `Health` single-object
    branch was left as-is per the reviewer's own prioritisation.

### Phase 7 (charts, tiles, fragment refresh)

- **Fragment set (recorded):** `tiles`, `checks`, `electricity`,
  `internet`, `wifi`, `health`, `devices` — the seven live sections. The
  top bar, bookmarks grid and export/import are NOT fragments: they carry
  user editing state, and refreshing them would fight the user.
- **Template structure:** `web/templates/index.html` keeps the page shell
  (`{{define "page"}}`) and includes each section with
  `{{template "<name>" .}}`; every section's INNER content lives in
  `web/templates/<name>.html` so the same partial renders inline and
  standalone. One template set (`ParseFS(web.FS, "templates/*.html")`);
  the fragment handler executes the named template with the same `pageData`
  (rebuilt per request — one code path, cheap at home-LAN rates).
- **Fragment route lives in `internal/links`** (recorded): links owns the
  index handler and the template set; `GET /fragment/{name}` is registered
  next to them, checked against a fixed seven-name whitelist before the
  template engine ever sees it (unknown → 404, no arbitrary lookup). A
  read-only same-origin GET, so `CrossOriginProtection` does not wrap it.
  The pageData build moved from `index` into a shared `pageData(r)` helper.
- **Refresh intervals (recorded):** tiles 10 s (§7 diagram), internet 10 s
  (live rates, compose polls every 5 s), checks 30 s and wifi 30 s (the
  default check/poll cadence), electricity/health/devices 60 s
  (slow-moving).
- **Recursive setTimeout per element, not setInterval** (recorded): the
  next fetch is scheduled only after the previous one settled, so a slow
  response can never pile up overlapping fetches. Failed fetches keep the
  old content. Refresh keeps running while the page is hidden (browser
  throttling is enough; no visibilitychange listener for a dashboard that
  is usually left open).
- **app.js budget:** 149 lines after the change (was 139), still ≤ 150
  (`TestAppJSSizeBudget`). Trims that made room, all behaviour-preserving
  (recorded): `syncEditClass` became one arrow function, `saveBookmarks`'
  body one line, `postOrder`'s fetch-init object one variable, the header
  comment one line shorter. The search and icon sections are untouched.
- **WAN area chart** (`internal/mikrotik/chart.go`, pure
  `wanChartSVG(samples, now)`): viewBox 720×140, X is TIME-based over
  `[now−24 h, now]` — the samples are minute buckets with gaps when the
  router was down, so only the time layout is honest (unlike the
  electricity chart's slot indices). Each series is one closed area path;
  scale = window max with a **1 Mbit/s floor** (recorded: quiet data is not
  amplified by noise) × 1.1 head-room, baseline 0 (rates are never
  negative). Colours via `.area-rx`/`.area-tx` CSS classes with
  `fill-opacity: 0.35` (SVG fill cannot use `var()`; the electricity-bar
  precedent), tx drawn first so the smaller magenta area stays visible.
  Fewer than two samples → empty `SVGDoc` and `Internet.Chart` stays empty
  → the template renders "Not enough samples yet." (observed live: the
  chart appeared once two minute buckets existed, ~1 min of 5 s polling).
- **Sparkline window (recorded):** the last **24 results within 24 h** per
  check (`sparkPoints`/`sparkWindow` constants) — ≈ the last hour at the
  default 30 s interval, but bounded by recency so an hourly check still
  shows its last day. Every recent row's latency counts regardless of ok
  (a down run's latency is the time until the failure — exactly what a
  sparkline should show around an outage). One query
  (`store.RecentCheckLatencies`, `row_number() OVER (PARTITION BY
  check_name …)`), re-ordered oldest-first in Go. Fewer than two points →
  `""` → no sparkline element, the "—" metrics unchanged. viewBox 64×18,
  1 px margins, max scale floored at 1 ms (zero-latency runs still draw),
  stroke via `.spark { stroke: var(--blue) }` (recorded: §8 fixes no
  sparkline colour).
- **Summary tiles** (`internal/links/tiles.go`, pure `buildTiles`): built
  from the ALREADY-computed panel data — no new queries, no re-query of
  the router (task constraint). Recorded rules: checks tile counts
  **up = total − down**, so an unknown check (a fresh start) counts as up,
  and the sub line names the first down check ("nas-ssh down" per §7);
  degradation hints follow the panels' own states (nil → "router data
  unavailable" / "no price data", unreachable → "router unreachable",
  nothing polled yet → "waiting for the first poll", a poll landed but no
  rate yet → wan "waiting for the first rate" while wifi already shows its
  known count, no slots → "no prices yet").
  Icons: ⚡ price, 🌐 WAN, ● checks, 📶 wifi (+ new-device count in the
  sub line).
- **SVG bodies stay numbers-only** (SVGDoc contract): every value in both
  chart builders is a `%.2f`-formatted number computed in Go; no check
  names, MACs or other user text reaches any builder. Any future SVG text
  would need html/template escaping or exclusion.
- **No-JS intact:** fragments are progressive enhancement only — every
  section renders inline server-side exactly as before; the fragment
  endpoints change nothing about that.
- **Review fixes (orchestrator, before archive; verdict NEEDS-FIXES):**
  - **CSS bug (real):** `.tile.down .tile-value` was grouped with
    `.tile.cheap .tile-value` under `var(--green)`, so a FAILING checks
    tile ("nas-ssh down") painted its value green — the opposite of §6's
    red = down. Split: `.tile.cheap` stays green, `.tile.down` is now red.
  - tasks.md 3.1 corrected to "fewer than two points → `\"\"`" (the code,
    design and spec delta all said two; the task said one).
  - **Degradation-hint accuracy (reviewer's optional finding, fixed):**
    after the first poll but before a rate exists, the wifi tile showed
    "— / waiting for the first poll" even though the poll had landed and
    `WiFi.Count` was known. `buildTiles` now splits that state on
    `Health.HasData` (set in the same all-or-nothing poll cycle as the
    client list): wifi shows its known count, wan keeps "waiting for the
    first rate"; the never-polled zero-value panel shows "waiting for the
    first poll" on both. Tiles tests extended for both states.

### Phase 8 (about page and license generation)

- **licenses.json is embedded (`go:embed`), not read at runtime**
  (recorded): §9 generates the file "before compiling" — it is a build
  input. Consequence (verified on the pinned toolchain): compiling
  `internal/about` REQUIRES the file (`pattern licenses.json: no matching
  files found`), so every compile path generates first — the Dockerfile
  (`RUN go generate ./...` before both builds), the compose test service
  (copies `/src` to a writable `/tmp/src`, generates, tests there — §10's
  pattern, finally introduced where the phase-1 note predicted) and
  `build.sh lint` (`go vet` type-checks, so it runs against a generated
  writable copy; the mount stays read-only and `tidy` remains the only
  command writing to the project). `go generate ./...` itself works on a
  bare checkout: package loading does not resolve embed patterns
  (verified). A runtime read would need two different lookup rules (the
  test binary's cwd is the package dir, the server's is `/`) or would have
  to ship the file into the distroless image; the embed keeps the licenses
  and the binary in lockstep.
- **Generator bootstrap** (recorded, found during apply): `go list -deps`
  loads `internal/about`, and resolving its embed pattern needs
  `licenses.json` to exist — chicken-and-egg with the very file the tool
  creates. Fix: `collect()` writes an empty `[]` placeholder when the file
  is missing, then lists, then writes the real list (go list never reads
  the content, only the file's existence).
- **go list format string** (recorded): §9's `{{with .Module}}…{{end}}`
  implemented as `{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}\n{{end}}`
  (path/version/dir fields). Verified on go1.27.5: stdlib packages have no
  `.Module` (the `{{with}}` guard skips them, matching the plan's elision),
  the main module appears with an empty version and the repo `Dir`, every
  dependency module appears once per package (deduped by path). The tool
  finds the repo root via `go env GOMOD` — `go generate` executes the
  directive's command from the package directory (`internal/about/`), not
  the repo root.
- **LICENSE discovery** (recorded): glob `{Dir}/LICENSE*`, first sorted
  match wins (modules name the file LICENSE, LICENSE.txt, LICENSE.md, …;
  verified: all seven dependency modules carry a plain `LICENSE`). The
  main module has none → recorded with an empty name/text, the page shows
  "no license file" (§11 row 8 wants every module of the binary listed,
  and the main module is one).
- **License-name heuristic** (recorded): first 20 lines — Apache License
  ("Version 2.0" → Apache-2.0), GNU GPL, Mozilla Public License, MIT
  ("MIT License" or "Permission is hereby granted, free of charge"), the
  Go authors' BSD wording ("Redistribution and use in source and binary
  forms" → BSD-3-Clause); fallback: first non-empty line capped at 80
  chars. Covers every license in the current graph (verified against the
  real files: pgx MIT, yaml/v4 Apache-2.0, x/ + stdlib BSD-3).
- **Vendor name/version map** (recorded): `sortable` → `SortableJS`
  1.15.7 (the §3 pin) — neither the directory name nor the LICENSE header
  ("All contributors to Sortable") carries either, and parsing the
  minified JS banner was rejected as fragile. Unknown vendor directories
  fall back to the directory name with no version.
- **Stdlib entry**: module "Go standard library", version
  `runtime.Version()` (the tool runs on the toolchain that builds the
  binary), name BSD-3-Clause, text from `$(go env GOROOT)/LICENSE`.
- **Version fallback `dev`** (recorded): `var Version string` is §9's
  exact `-ldflags -X` target; `displayVersion()` returns `dev` when empty
  (plain `go run`/`go test` never runs ldflags). Both Dockerfile builds
  inject `-X …internal/about.Version=$(cat VERSION)`; on the mockapi
  binary (which does not link `internal/about`) the `-X` is ignored — the
  task asked for both commands. The 0.1.0 proof is the phase check (the
  running image's page), not a unit test.
- **Handler location** (recorded): `internal/about.Register(mux)` adds
  `GET /about`, mirroring `links.Register`; the page needs neither the
  database nor the config, so the package has no TestMain skip and its
  tests run under any `go test` (unlike `internal/links`, which skips
  everything without `DATABASE_URL`).
- **No-JS expansion**: pure `<details>/<summary>`; app.js untouched
  (149 lines, `TestAppJSSizeBudget` green). The CSS additions use only
  theme variables (`TestTheme` green); the top bar's ⓘ is now
  `<a href="/about" class="icon-btn">` styled like the other icon buttons.
- **Template**: `web/templates/about.html` (`{{define "about"}}`), parsed
  on its own by `internal/about` (`ParseFS(web.FS,
  "templates/about.html")`); it also joins the `templates/*.html` set
  `internal/links` parses (a new named template, no conflict).
  html/template escapes module names and license text (generated, but not
  trusted input — a test asserts the escaping).
- **Degradation**: an empty or malformed embedded licenses.json → the page
  renders 200 with the version and "licenses unavailable". A MISSING file
  is not reachable at runtime under the embed (it fails the compile, which
  the generate-first wiring prevents); the degradation test drives the
  template directly.
- **`TestIndexPage`** now asserts `href="/about"` is present AND the
  "arrives in phase 8" placeholder text is gone.
- **README**: `scan`, `smoke` and `all` are noted as planned (recorded
  choice: mention, don't omit); the MikroTik read-only-user section is
  kept unchanged; setup documents both the local test stack (no secrets —
  `config.compose.yaml` + mockapi) and the real deployment (secrets via
  environment / gitignored `.env.local`, `-e NAME` pass-through to the
  image).
- **Review fixes (orchestrator, before archive; verdict NEEDS-FIXES,
  doc-only):**
  - README "Real deployment": the `podman run` example now passes
    `--read-only --cap-drop=ALL --security-opt=no-new-privileges:true`, so
    the "hardened for production use" sentence is actually true of the
    copied command (those three are runtime flags, not image properties —
    only distroless + non-root come from the image; the sentence now says
    so).
  - tasks.md 1.2 corrected to the real directive
    (`go run github.com/sigurs/home-dashboard/tools/genlicenses`, absolute
    path) — the archived record now matches `internal/about/generate.go`.

### Phase 9 (hardening and wrap-up)

- **Trivy pinned by digest, resolved from the local store** (recorded):
  `TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:2549d88efbca87517ad102cbd43e741624b5ecd04cb86fa17798774f5a80844c"`
  — the §3 digest. Verified before use: the digest reference resolves
  from the local podman store WITHOUT network and `trivy --version`
  prints `0.77.0`. The planned fallback (tag the local image, pin by tag)
  stayed unused. Trivy runs only as a container; nothing is installed on
  the host.
- **Scan container pattern** (recorded): one `podman run --rm` per
  target, always with the project mounted read-only at `/src`, the Trivy
  DB cache in the named volume `trivy-db` (`--cache-dir /cache`, so only
  the first run needs network for the ~150 MB DB download), `-w /src`
  (where `.trivyignore` would be picked up), `--severity CRITICAL,HIGH
  --exit-code 1`, wrapped in `timeout 600`. No docker/podman socket and
  no host credentials are mounted anywhere — `podman save` runs on the
  host (the engine's own export path), the scan container only ever sees
  tar files.
- **Image scan scratch: `mktemp -d` outside the repo, cleaned by an EXIT
  trap** (recorded; chosen over a gitignored in-repo dir — hundreds of MB
  of tars must never sit next to the sources — and over piping `podman
  save` into trivy's stdin, which is not a documented `--input` mode).
  Implementation note from the first run: clearing the trap with
  `trap - EXIT` SKIPS the cleanup, so `cmd_scan` now removes the scratch
  dir explicitly after the loop and clears the trap afterwards; the trap
  stays armed as the safety net for the failure/timeout paths. Verified:
  no `tmp.*` dirs left after a successful scan.
- **Trivy findings: none** (row 9). Trivy 0.77.0 with `--severity
  CRITICAL,HIGH` found **zero** vulnerabilities and **zero** secrets on
  all three targets: `trivy fs` on the project (go.mod graph — pgx v5.13.0
  and yaml/v4 v4.0.0 clean), the `home-dashboard` image (debian 13.8
  distroless base + the gobinary) and the `home-dashboard-mockapi` image.
  Nothing to fix, nothing to record as a CVE, and therefore **no
  `.trivyignore`** — the file was not created. The scan saw the whole
  working tree, including the untracked owner-deployment files and the
  gitignored `.env.local` (the scan reads it as bytes; no agent ever
  opens it, §0); no finding came from them.
- **Smoke: EXIT trap for `down`** (recorded): `cmd_smoke` sets
  `trap cmd_down EXIT` right after `up`, so the stack comes down on every
  exit path — a failed check, the health-wait timeout, Ctrl-C — not just
  the happy path. Under `all` the trap fires at script exit, which is
  exactly when smoke finishes, so `all` also leaves the stack down.
  The health wait is `timeout 120 bash -c 'until curl …/healthz; do sleep
  2; done'` — the timeout IS the §10 120 s budget.
- **Electricity fragment is polled, not checked once** (recorded): the
  startup price fetch runs in a goroutine and races the mockapi
  container's start, and the fetcher only retries every 30 min, so a
  single immediate assertion could see "No data." in a healthy stack.
  Check 2 requires all seven fragments to return 200, then polls
  `/fragment/electricity` until it contains `c/kWh` (bounded 60 s).
- **Bookmark group id is scraped from the index page** (recorded): the
  add-bookmark form's hidden `group_id` input, because `/api/export`
  carries no ids and the db volume outlives the run — the seed group's
  id is whatever it happens to be. The good POST sends
  `Origin: http://localhost:8080` explicitly (a browser would; curl
  doesn't) and must answer 303; the evil POST sends
  `Origin: http://evil.example` explicitly — the header is never assumed
  from curl's defaults — and must answer 403.
- **JSON validation: `python3 -m json.tool` on the host** (recorded):
  already installed (the owner writes Python), so nothing is added; the
  golang-container alternative would need a host-networked container just
  to parse a string. Checks stay plain curl + grep otherwise; localhost
  only; no new dependencies.
- **The smoke bookmark is left behind** (recorded): deleting it would
  need its id, which no endpoint exposes (the export has no ids); one
  stale extra bookmark in the LOCAL test stack's db volume is harmless.
  Recorded rather than engineered around.
- **Smoke logic stays inline in build.sh; no Go tests for it**
  (recorded): build.sh is bash; a test harness for shell code that the
  row-9 check exercises end to end would be ceremony. Existing Go tests
  are untouched (no Go file changes in this phase) and stay green.
- **`all` is a plain sequence** (recorded): `cmd_lint; cmd_test;
  cmd_image; cmd_scan; cmd_smoke` under `set -e` — the first failure
  stops the run, which is §10's semantics. Usage text and the README's
  build.sh table gained the three commands; the "(scan, smoke and all
  arrive in later phases)" note is gone from both.

### Post-plan: owner local deployment (after phase 9, at the owner's request)

Not a PLAN phase and not an OpenSpec change — an owner-requested addition
like 05b, recorded here. The owner asked for a local deployment to test
with their real MikroTik and SearXNG.

- **Files**: `compose.deploy.yaml` + `config.deploy.yaml` (db + dashboard
  only, NO mockapi: the dashboard talks to the real router, the owner's
  SearXNG and the real api.spot-hinta.fi), plus `build.sh deploy` /
  `deploy-down` and a README section. The two YAMLs carry NO secrets —
  every value is a `${VAR}` the config expands from the dashboard's
  environment, passed through by compose from the host environment. The
  owner sources `.env.local` themselves (`set -a; . ./.env.local; set +a`);
  no secret ever passes through the agent or a committed file.
- **Decisions**:
  - Separate image tag (`home-dashboard:deploy`) and separate data volume
    (`db-data-deploy`) so the owner's real data stays apart from the test
    stack's mock data (same compose project → same volume prefix).
  - Both stacks bind host port 8080 — run one at a time (recorded in the
    README and the owner checklist).
  - `insecure_skip_verify: true` in `config.deploy.yaml`: home routers
    usually ship a self-signed certificate, so verification is off for
    this local test deployment. The file comments say how to switch to
    `ca_file` for real verification (ca_file wins when both set, phase 6).
  - `MIKROTIK_URL` must be host-only with NO `/rest` suffix (the client
    appends `/rest/...` itself) — documented in the file, the README and
    the owner checklist.
  - `build.sh deploy` WARNs (never prints values) when the MikroTik
    variables are unset instead of aborting: the page degrades gracefully
    (router panels empty), and an abort would be heavier than the problem.
  - The checks list ships one self-check (always up) plus commented
    examples; the owner adapts targets to their LAN.
  - **podman-compose gotcha (found while iterating on the UI):**
    `up -d --build` rebuilds the image but keeps the running container
    when the compose config is unchanged — code-only changes (CSS, Go)
    never reached the page. `up` and `deploy` now pass
    `--force-recreate`, so every up runs the fresh image; the db restart
    takes seconds and its data lives in the named volume.
  - The deployment was verified end to end with DUMMY environment values
    (never the owner's): the stack builds, starts, serves `/` and `/about`,
    and the router panels degrade as expected when the dummy router URL is
    unreachable; then it was stopped and the test volume removed so the
    owner starts from a clean database.
  - **Real-router run (owner's env, values never printed):** the first run
    showed "no address on interface ether1" — the example default
    `wan_interface: ether1` does not exist on the owner's router as an
    addressed interface. Probing the router's REST API (read-only GETs,
    credentials only in the shell) showed the public address lives on a
    VLAN interface named `wan`, so `config.deploy.yaml` now sets
    `wan_interface: "wan"`. After a restart the internet panel shows real
    rx/tx rates and the public IP, wifi/health/devices tiles populate.
  - **Trailing slash:** the owner's `MIKROTIK_URL` ends with `/`. Harmless
    for the app (`NewClient` trims it, client.go), but raw curl calls
    against the REST API need the slash stripped or they 404.

### Post-plan: dashboard layout and glass theme (owner feedback)

The owner checked the running deployment and asked for three things: a
layout that fits the viewport without scrolling, no underlined blue links,
and transparency — "Tokyo Night inspired, not strict". Changes (all in
`web/static/app.css` + two attribute additions in `index.html`):

- **No-scroll dashboard grid** on screens wider than 800 px: the index
  page (`body.dashboard-page`) becomes a fixed `100dvh` grid — tiles row
  on top, bookmarks filling the left column (scrolling inside themselves),
  the six live panels in two columns on the right, each panel scrolling
  its own content. Narrow screens and edit mode keep the old stacked
  flow (edit mode via `body:has(#edit-toggle:checked)` / `body.editing`),
  and the about page is untouched (its body is `.about-page`, not
  `.dashboard-page`). **This deviates from PLAN.md §7's scrolling layout
  by owner request; PLAN.md itself stays untouched** (same open question
  as the §9 config example — the owner has not asked to update the plan).
- **Links**: `--fg-dim`, no underline by default; cyan + underline on
  hover/keyboard focus (the old underlined `--blue` is gone). The ⓘ
  icon link keeps its no-underline look and gains the cyan hover.
- **Glass theme**: panels, top bar and tiles became translucent
  (`--glass*` rgba variables = the palette colours with alpha) with
  `backdrop-filter: blur(var(--blur))`, over a subtle two-colour radial
  gradient (`--bg-grad`, blue top-left / magenta bottom-right at 9 %
  alpha). All new colours are `:root` variables, so TestTheme's
  "palette in :root, no literals outside" rule still holds; the 15
  original palette variables are unchanged (inspired, not strict).
- Static files are embedded, so the running image had to be rebuilt
  (`./build.sh deploy` does `--build`); browsers need a hard refresh
  (Ctrl+Shift+R) to pick up the new CSS.
- **Follow-up (owner: the card scrollbars looked ugly unthemed, and most
  cards should not need scrolling):**
  - All scrollbars are slim and dark: `scrollbar-width: thin` +
    `scrollbar-color` (Firefox) and the `::-webkit-scrollbar` equivalents
    (Chrome/Safari), in palette colours via variables — TestTheme's
    no-literals rule still holds.
  - Vertical space reclaimed: body padding 2 → 1.25 rem, panel padding
    1 → 0.75 rem (vertical), topbar margin and grid gaps tightened.
  - Grid rows weighted `1 / 0.85 / 1.15` instead of equal thirds, so the
    wifi-table row (the tallest panel) gets the most height.
  - Charts capped at 6 rem (`max-height` on `.chart`) and `SVGDoc` now
    renders `preserveAspectRatio="none"`, so a capped chart fills the
    width instead of letterboxing — wide-but-short viewports can no
    longer grow the chart until the panel overflows.
  - Estimated content heights (wifi table with 10 clients, electricity
    with the 720×140 chart) now fit a 1080p-class viewport in every
    panel; on shorter screens wifi/electricity may still scroll, but
    with the themed slim scrollbars. The new-devices panel was already
    a closed `<details>`, so it stays compact.
  - **Second round (owner: cards still scrollable):** the real culprit
    was browser-default margins — no reset existed anywhere, so every
    `<h2>` paid ~21 px underneath and every `<p>` ~32 px around, i.e.
    ~85 px of invisible height per panel. Dashboard-only density rules
    (scoped with `:not(.editing):not(:has(#edit-toggle:checked))` so the
    stacked flow, edit mode and the about page keep the defaults) now
    tighten heading/paragraph margins, panel padding, body padding, the
    price headline, chart caps (4.5 rem, 3.5 rem on windows shorter
    than 820 px) and the wifi table, and the grid rows are weighted
    (1 / 0.75 / 1.1) against measured content heights (electricity
    ~200 px, internet/health ~150 px, wifi ~215 px with ten clients,
    checks ~110 px with the single configured check).
  - **Third round (owner: electricity and wifi still scrollable):** the
    wifi table now sits behind a collapsed `<details>` ("Wifi clients
    (10)" heading carries the summary; the table opens on demand), so
    row 3 shrank to the wifi summary + the closed devices list and the
    grid rows were re-weighted `1 / 0.7 / 0.3` — electricity's row gets
    the most height and fits without scrolling. The public IP in the
    internet panel is blurred until clicked (`filter: blur`, owner:
    privacy on a shared screen); the reveal state lives in a JS Set
    because the 10 s fragment swap recreates the element. The IP text
    stays in the served HTML — a visual hide, not a security
    boundary. PLAN.md §7's "about 150 lines" for app.js became 187
    with this feature, so `TestAppJSSizeBudget` now guards 200 — still
    progressive enhancement only.
  - **Fourth round (owner: some cards are now too long for their
    content):** the fr-weights stretched short cards (the single-check
    panel, the bookmark column, the collapsed wifi row) to fill the
    viewport. The grid now uses content-sized rows with
    `align-content: start` and `align-self: start` on the bookmarks
    column: every card is exactly as tall as its content, leftover
    space stays at the bottom of the page as background. The main
    area's `overflow: auto` is only a safety valve for very short
    windows (themed slim scrollbar instead of clipping).
  - **Fifth round (owner: the edit view feels clunky — "it changes the
    layout completely"):** edit mode used to collapse the whole
    fixed-viewport grid into a stacked document, inflate the chip row
    and every bookmark list with always-visible add forms, and append
    a full export/import panel. It now keeps the dashboard layout
    unchanged: the grid stays, edit-only controls appear in place, the
    add-new forms and item-edit forms open as anchored popovers
    (`position: absolute` under their trigger), the add-group form is
    a single compact row, and export/import moved into a top-bar ⋯
    popover. Panel/bookmarks overflow went back to visible so
    popovers are not clipped — the main area's `overflow: auto` is
    the scroll safety valve. Stacking order: `.topbar` z-index 25,
    `.panel:has(details[open])` z-index 20 (backdrop-filter creates
    per-panel stacking contexts). The density rules lost their
    `:not(.editing)` guards so toggling edit mode shifts no spacing.
  - **Sixth round (owner: the bookmark column is much wider than the
    others):** `.groups-grid` switched `auto-fill` → `auto-fit` (an
    empty track read as a phantom fourth column), and the dashboard
    grid's columns went from 3fr/2fr/2fr to equal thirds — content
    fits the column, not the other way round. The wifi panel got an
    `overflow-x: auto` safety valve so the client table scrolls
    horizontally on narrow windows instead of bleeding into the next
    panel.
  - **Seventh round (owner: hover the electricity chart to see the cost
    and when — "the usual chart tooltip"):** every 15-minute slot
    carries a transparent full-height `<rect class="bar-hit">` whose
    `data-tip` attribute holds "00:15 · 52.345 c/kWh · normal" (three
    decimals per §6; tomorrow's slots carry the weekday because the
    chart spans two days). One delegated `mousemove` handler in app.js
    floats a themed `.chart-tip` div at the cursor (instant,
    cursor-following — the first attempt used native SVG `<title>`,
    which the owner rejected as slow and OS-styled). The tip div lives
    in `<body>`, outside the 60 s fragment swap, so a refresh cannot
    destroy it mid-hover; `pointer-events: none` keeps it from
    blocking the mousemove it follows. `.bar-hit` uses
    `pointer-events: all` + crosshair cursor so the thin visible bars
    get a comfortable hover target. `chartSVG` takes the display
    location for the times. App.js grew to 208 lines; the size budget
    went 200 → 250.

### Post-plan incident: deploy/test compose collision (and the fix)

Running `./build.sh test` while the owner's deployment was up broke the
deployment: both compose files shared the compose project name
(`home-dashboard`, taken from the directory), and podman-compose's
`run --rm test` reconciled the whole project — it deleted the deployment's
`dashboard` container and recreated its `db` container, so the owner's page
went down.

**No data was lost.** The recreated db container kept the deployment's
volume mount, and the tests run inside a throwaway database on the server
(`throwawayDatabase` in TestMain), so the owner's `postgres` database was
never touched — row counts (3 bookmarks, 1 group, 3 shortlinks, 21
devices, 100 price rows, 20 wan samples, 42 check results) were verified
identical before and after.

**The fix** (this commit):

- `build.sh deploy` / `deploy-down` run under `-p home-dashboard-deploy`,
  a separate compose project: container names can no longer collide with
  the test stack's (`home-dashboard_*`), in either direction.
- `compose.deploy.yaml` pins its data volume's name
  (`home-dashboard_db-data-deploy`) instead of letting compose prefix it
  with the project name, so the project rename does not orphan the
  existing data volume (no copy, no ownership games in rootless podman).
- Re-verified: the full test suite (with real DB tests) now runs green
  *while the deployment is up* — the two stacks no longer interfere. The
  README's "one stack at a time" note stays true for the shared host port
  8080.

### Post-plan: todos panel (owner request, OpenSpec change `add-todos`)

Simple todos on the index page: title, optional due date, priority
(high/medium/low), done state. Planned in `openspec/changes/add-todos/`
(proposal, three spec deltas, design, tasks) before implementation.

- **Schema**: `migrations/003_todos.sql` — `todos(id, title, due_date,
  priority CHECK high/medium/low, done, position)`. `position` carries the
  manual drag order, the same column the links tables use; new todos append
  at `MAX(position)+1`.
- **Store/handlers**: `internal/store/todos.go` (plain functions over the
  pool, `ErrInvalidEntry` validation) and a new `internal/todos` package
  mirroring `internal/links` (form CRUD + `POST /todos/{id}/done` +
  `POST /api/todos/order`, all wrapped in `CrossOriginProtection`, PRG
  303 with `?error=`). The done toggle carries the explicit target state
  in a hidden form field — no blind flip, works without JS.
- **Ordering**: drag reordering mirrors bookmarks/shortlinks exactly —
  ⠿ drag handles (later revised: always visible — see the revision
  entry below), the vendored SortableJS (~7 new app.js lines,
  within the 250-line budget), one order endpoint per list. The panel
  renders two lists (active / completed), each ordered by `position, id`;
  one position column is safe because positions are only compared within
  a list. Reordering needs JS, like the existing lists.
- **Completed visibility**: hidden by default behind a "Show completed
  (n)" checkbox + `:has()` disclosure (the project's edit-toggle idiom,
  no JS); edit mode revealed the list via CSS so completed todos stayed
  editable/deletable/reorderable — later revised: that reveal is gone,
  the disclosure is the only reveal path (see the revision entry below).
  A `<details>` element was the first sketch but cannot be forced open
  without JS — recorded deviation (design.md Decision 5). State resets
  on every page load.
- **Urgency colours** (fixed thresholds, server-computed in
  `todos.PanelData`): red = overdue or due today, yellow = due within the
  next 3 days, green = further out; no due date or done renders neutral.
  Priority badges use orange/blue/muted so red/yellow/green stay reserved
  for urgency.
- **Export/import**: `/api/export` gains `"todos":[…]` (always emitted,
  `[]` when empty). `/api/import` replaces todos **only when the JSON
  carries a `todos` key** — present (even `[]`) replaces in the same
  transaction as the links/bookmarks; absent or null leaves stored todos
  untouched, so pre-todos exports import without data loss (owner
  directive; implemented as a pointer field, `ExportData.Todos`). The
  top-bar popover's confirm text and placeholder were updated to match.
- **Grid**: the wide layout gains a fifth row `"todos . ."` under the
  bookmarks column; narrow screens keep the stacked flow — later
  revised: replaced by the `.left-col` wrapper so the panel sits
  directly under the bookmark card (see the revision entry below).
- Deliberately not done (proposal non-goals): no URL field, no
  "clear completed" bulk action, no seeding of todos, no search
  integration, not a `/fragment/…` section (live swaps would clobber
  in-progress edits), no config.
- Verification: `./build.sh lint` and `./build.sh test` green (store,
  handler, index-rendering and export/import tests, including the legacy
  no-`todos`-key import and the reorder atomicity). `./build.sh smoke`
  was not run — it calls `up`/`down`, which the owner asked to leave
  alone while the deployment is live; the end-to-end click-through is
  part of the owner's deploy check below.

### Post-plan: chart now-highlight and wifi MAC blur (owner feedback)

- **Electricity chart "now" highlight (owner: the current time should
  stand out, "maybe by color"):** the slot containing `now` draws a
  full-height `<rect class="now-band">` behind its bar (translucent
  magenta, `fill-opacity: 0.15`) and the `now-line` became a solid
  1.5 px magenta line (was a 1 px dashed `--fg` line — too subtle).
  Magenta is unused by the price-class colours (green/yellow/red/cyan),
  so it reads as "now" rather than as a price category. The band is
  computed in `chartSVG` from the slot times; the DST chart test asserts
  exactly one band (its synthetic `now` sits on slot 24's start).
- **Wifi client MACs blurred (owner: like the public IP):** the reveal
  mechanism was generalised — `data-reveal-ip` → `data-reveal`,
  `revealedIPs`/`syncIPSecrets`/`toggleIPSecret` →
  `revealedSecrets`/`syncSecrets`/`toggleSecret`, CSS `.ip-secret` →
  `.secret` — and the wifi table's MAC cell uses the same span pattern
  (blurred, click or Enter/Space reveals per value, keyboard-accessible,
  hover keeps it blurred). The wifi panel is a fragment, so revealed
  state survives swaps via the existing Set pattern. The MAC stays in
  the HTML: a visual hide for shared screens, not a security boundary.
  The devices panel's MACs got the same treatment (owner: yes).

### Post-plan: todos layout and always-on controls (owner feedback)

Owner, after seeing the implemented todos panel: *"Also the todo should be
directly under the links thing - and todo should be addable outside the edit
mode for easy add/edit/reorder"*. Both revisions went into the change
artifacts first (proposal, the `todos`/`dashboard-server` deltas, design.md
Decisions 4–6 and the risks), then into the code;
`openspec validate add-todos --strict` stayed green throughout.

- **Placement (owner: "directly under the links thing")**: the first
  implementation used a fifth grid row (`"todos . ."`), which opened a
  visible gap whenever the middle/right panels outgrew the bookmark card —
  row 5 starts below row 4, not below the card. The bookmark area and the
  todos panel now share a `.left-col` wrapper that owns the `bookmarks`
  grid area: below 801 px it is `display: contents` (the stacked flow is
  unchanged), above it a flex column with the grid's 0.75rem gap — the
  todos panel sits snug under the bookmark card at any column height. The
  wrapper is a DOM change, and `main > …` selectors match the element
  tree, not the box tree, so two selectors adapted with it: the dashboard
  density rule gained `main > .left-col > section.panel` (the todos panel
  keeps the same padding/width treatment as before), and the two stale
  entries left the margin-neutralising list.
- **Controls outside edit mode (owner: "easy add/edit/reorder")**: the
  todos panel is self-contained — a compact quick-add row (title + due
  date + priority + Add, posting the existing `POST /todos` route with the
  same PRG `?error=` flow), and per-row ⠿ handle, ✓/↺ toggle, ✎ popover
  and 🗑 delete all render without `edit-only`. Bookmarks, short links and
  groups keep their edit-mode gating. No app.js change: the Sortable init
  already covered both todo lists, and the 250-line budget is untouched.
- **Completed visibility, decided and recorded**: the first draft revealed
  the completed list in edit mode because completed todos then had no
  other way to stay editable. With every control always available that
  rationale is gone, so the `body:has(#edit-toggle:checked)` reveal was
  removed — the "Show completed (n)" disclosure is the only reveal path
  (design.md Decision 5; the spec delta says so explicitly).
- Tests: the index-rendering tests assert the wrapper order
  (wrapper → bookmarks → todos → status-checks) and the ungated controls
  (quick-add row present; no `edit-only` inside either todo list); the
  completed-list slice is bounded at the section end so those checks only
  see the panel. `./build.sh lint` and `./build.sh test` green;
  `./build.sh smoke` still not run (owner constraint, as above).

### Post-plan: button house style and dd.mm.yyyy due dates (owner feedback)

- **Buttons (owner: the todos Add, 🗑 delete and Save buttons "do not
  fit the style"):** the app had no button styling at all — every
  `<button>` rendered as the browser's default light-grey 3-D box
  against the dark glass theme; the todos panel was simply the first
  place one was always visible. One quiet base style now covers every
  form button in the app (add rows, the popover Save/Add/Import
  buttons, the device Acknowledge button): `--bg-hl` background,
  `--border` 1 px, 4 px radius, cyan on hover and keyboard focus. The
  small icon buttons in the todo rows (✓/↺/🗑) keep a flatter variant
  (`.todo-done button, .todo-actions button`) with the same cyan hover.
  `color-scheme: dark` joined `:root` so the native date-picker and
  select chrome render dark too.
- **Due-date display (owner: "dd.mm.yyyy"):** the todos panel renders
  due dates with the Go layout `02.01.2006`. The date inputs and the
  export/import JSON keep ISO `YYYY-MM-DD` — the input's value format
  and the machine-readable format are fixed by the platform and the
  export contract; only the visible label changed.

### Post-plan: per-check privacy flag (owner request)

Owner: *"Can we get the uptime checker a 'privacy option' per entry? If
that is chosen the entry should be blurred and only visible when clicked
same to ip."* Checks are config-driven (no edit UI), so the option is a
per-entry `private: true` key in the checks list. When set, the check's
name renders with the existing blur-and-click reveal markup
(`.secret` + `data-reveal`, the generalised IP/MAC mechanism) — status
dot, latency, uptime and sparkline stay visible, so the row is
anonymous but still useful on a shared screen; app.js needed zero
changes and the revealed state survives the panel's 30 s fragment swap
via the existing Set pattern. Known quirk inherited from the mechanism:
the blur keys on the value, so two checks sharing a name would reveal
together. Documented in the README checks table and config.example.yaml.
Implemented directly (owner chose the fast path over an OpenSpec
change).

### Post-plan: host metrics over SNMP (owner request, OpenSpec change `snmp-host-metrics`)

Owner: *"I need to see CPU/Memory/Disk utilization in addition to just uptime
on some of the hosts"*, and later: *"snmp needs to be disable/enable per host
in the ui"*. Approved on 2026-12-22: SNMPv3 only with one shared user, the
library `github.com/gosnmp/gosnmp` v1.47.0 and the test-only base image
`alpine:3.25` (digest in the Dockerfile and PLAN.md §3).

- **Off by default, per check.** `checks.snmp_enabled` alone decides whether a
  host is polled; credentials or a stored host never cause traffic.
- **gosnmp version.** On 2026-12-22 v1.47.0 was the newest release, with no
  newer advisory. It is also the minimum: GHSA-w96x-5v55-24xx (critical) has no
  CVE number, so Trivy may not report an older version.
- **No SNMP v2c.** Its password travels in clear text and the page has no
  login, so any LAN visitor could collect it by pointing a check at their own
  machine.
- **Memory needs the 64-bit counter type.** net-snmp sends `memSysAvail` as
  Counter64. Skipping it still gives a plausible number, from the generic RAM
  entry that counts cache as used, so the integration test checks for it.
- **Test agent.** `snmpd` in compose.yaml is a real net-snmp agent with dummy
  credentials. `SNMP_TEST_HOST` points the tests at it; without it they skip.
- **Open risks.** gosnmp issue #643: an answer that is authenticated but not
  encrypted is accepted; the fix is planned for v1.48.0. A LAN
  visitor can make the server send SNMP reads to any host and port, as with the
  TCP and HTTP checks. Captured SNMPv3 hashes can be attacked offline, hence
  the long random passphrases.
- **Known limit.** Unraid's `/mnt/user` is not in the agent's storage table, so
  the fullest array disk is shown instead of the array's total.

### Post-plan: UI refresh and the reusable theme (owner request, OpenSpec change `ui-refresh`)

2026-12-23. This replaces the glass theme and the button style described above.

- **Owner's choices:** a night city behind the page, thin-line "terminal" panels
  with a pixel icon in each title, and a look that other personal tools can reuse.
- **Rejected on the way:** a generated skyline ("not pixel art - just squares"),
  rounded cards with a gradient ("generic"), a two-pixel frame with title strips,
  and coloured top lines.
- **Split:** `web/static/night-city/` is the theme and knows nothing about the
  dashboard; copy the folder to use it elsewhere. `DESIGN.md` in it describes the
  design. `app.css` holds only this page's layout and parts. The theme is in a
  cascade layer, so `app.css` always wins. Tests keep the documentation, the
  prefixes and the version in step with the stylesheet.
- **Meters:** yellow from 75%, red from 90%. The limits are 74.5 and 89.5 because
  Chromium and Firefox disagree about a value equal to a limit.
- **Titles sit above their panel**, so a panel must not set `overflow`. The wifi
  table scrolls in its own box.
- **Search never hid anything before:** `display: flex` on the rows beat the
  `hidden` attribute. The theme now enforces it.
- **801 to 1100 px uses two columns.** Three left no room for names.

### Post-plan: forms keep their input, no + outside edit mode (owner request, OpenSpec change `fix-form-input-loss`)

2026-12-23. Owner: *"if I add a new status check with invalid target, it wont let
me fix it but empties it"* and *"if I press + in the top bar there appears a
second +"*.

- **Forms:** `app.js` sends the add and edit forms with fetch and reads the
  existing redirect: `/?error=…` keeps the form open with the message inside it,
  `/` loads the page. The handlers are unchanged, and without JavaScript the
  error still shows on the page. The script picks forms by class
  (`KEEP_INPUT`); a template test fails for a form that is not listed.
- **The message is scrolled into view.** The add-check form can reach below the
  window, where the error would go unnoticed.
- **Top bar:** the + that only turned on edit mode is gone. Hiding it in edit
  mode and letting it open the add form was tried first; the owner found it
  unnecessary next to the ✎ button. Edit mode shows one +, for short links.
- **`app.js` line budget** raised from 250 to 300; the file has 269 lines.
- **Checked in Chromium and Firefox** in a container, against a temporary stack.
- **Found here, fixed since:** forms the browser sends itself got a 403 on plain
  http, see the `same-origin-referrer-policy` entry.

### Post-plan: a todo marked done can be undone for a minute (owner request, OpenSpec change `todo-done-undo-window`)

2026-12-23. Owner: *"When I click something done in the todo, I would like it to
not immediately disappear. Give it like a minute or something and then fade it
out - this way I can revert a misclick easy"*.

- **Only the display waits.** Done is stored at once, so other tabs and devices
  see the todo as completed, and the "Show completed" count includes it.
  `app.js` moves the completed row back into the active list for 60 seconds.
- **`sessionStorage` holds the end time per todo**, so that the minute survives a
  page load. Where the browser blocks site data, it ends with the next page
  load. Without JavaScript a done todo goes straight to the completed list.
- **The row waits** while it is hovered, focused or edited, or any todo is
  dragged. With reduced motion it moves without a fade.
- **`app.js` line budget** raised from 300 to 320; the file has 313 lines.

### Post-plan: edit mode stays on, outdated sections, testing a check (owner request, OpenSpec change `edit-stale-test-usability`)

2026-12-23. The owner asked for *"other usability ideas"* and picked these
three.

- **Edit mode stays on** for the one page load after a save, add or delete made
  in it. A `sessionStorage` flag does it, not a URL parameter, which would
  survive reloads and bookmarks. The refresh stays paused in edit mode, so a new
  check shows no result until it is off.
- **Outdated sections:** a live section that could not be refreshed for three
  intervals, and at least a minute, loses its colours and says "last updated N
  min ago". A refresh now fails after 10 seconds, so a server that hangs counts.
- **Test button** in the check forms: `POST /api/checks/test` runs the check
  once with the rules of a saved check and stores nothing. SNMP is not tested.
  The target is not logged, because it can belong to a private check.
- **Accepted risk (SSRF):** anyone who can open the page can make the server
  connect to an address of their choice and see the outcome. A saved check
  already allows the same, and private addresses are what the dashboard
  monitors. Limits: same-origin only, 10 seconds, 4 tests at a time, no
  redirects followed, no response body returned, detail cut to 200 characters.
  An ssh test can take 20 seconds, 10 to connect and 10 for the banner, and that
  second part does not end when the browser disconnects.
- **`app.js` line budget** raised from 320 to 380; the file has 378 lines.
- **Checked in Chromium and Firefox** in a container, against a temporary stack.

### Post-plan: check and poll durations must be greater than 0 (OpenSpec change `reject-nonpositive-durations`)

2026-12-23. Found by reading the code, approved by the owner.

- **Cause:** a check saved with the interval `0s` or a negative one stopped the
  whole server, because Go's `time.NewTicker` panics on it. The check was
  already stored, so every restart stopped again.
- **Rule:** a check's interval and timeout must be greater than 0 when it is
  created, updated or tested, and in the config file, where
  `mikrotik.poll_interval` must be too. There is no other minimum.
- **A stored check that breaks the rule is not run.** An error in the log names
  it; the other checks keep running, and it can be corrected or deleted on the
  page.
- **A tcp check with the timeout `0s` no longer runs.** That used to mean "no
  limit". The panel keeps showing its last result until retention removes it
  after 7 days. In the config file the value stops the server from starting.

### Post-plan: forms work over plain http under any name (OpenSpec change `same-origin-referrer-policy`)

2026-12-23. Found while checking `fix-form-input-loss`, approved by the owner.

- **Cause:** with `Referrer-Policy: no-referrer` browsers send `Origin: null`
  with the forms they submit themselves (done toggle, delete, import, and all
  forms without JavaScript). Over plain http under a name or IP other than
  localhost they also leave out `Sec-Fetch-Site`, so the cross-origin protection
  answered 403. Forms sent by the script were not affected.
- **Fix:** the policy is now `same-origin`. Our own posts carry the real
  `Origin`, and other sites still get no `Referer`.
- **`Origin: null` stays rejected.** A sandboxed iframe on a hostile site sends
  it too, so trusting it would defeat the CSRF defence.

### Post-plan: todo changes update only the panel (owner request, OpenSpec change `todo-inplace-updates`)

2026-12-23. Owner: *"Why do we get page reloads when todos are trigged?"*

- **No page load** after adding, editing, deleting, completing or reopening a
  todo. The server is unchanged: `app.js` already received the full page after
  each form it sent, and now puts that page's todo panel in place of the shown
  one. Without JavaScript the page still reloads, and so do the other panels.
- **Kept:** the quick-add row, open edit forms and "Show completed" are moved
  into the new content, so typed text is not lost.
- **One request at a time.** Two parallel ones can be handled in either order,
  and an older answer would then replace a newer one. A request also waits for a
  running drag and for its order to be stored; while one runs, no drag starts.
- **A failed toggle or delete** shows its message in the todo's row until the
  next attempt or update.
- **Double click:** a second toggle at the same place within half a second is
  ignored, because it would undo the first or hit the row that moved there.
- **Accepted:** after an update of the server, an open page has the old script
  and gets newer HTML, like the live sections do. One page load fixes it.
- **`app.js` line budget** raised from 380 to 450; the file has 450 lines.
- **Checked in Chromium and Firefox** in a container, against a temporary stack.

### Post-plan: pull request panel (owner request, OpenSpec change `github-prs-panel`)

- **Token check (2026-12-23).** The owner tested a fine-grained token of
  `SigursAgent` with read-only Pull requests, Actions and Commit statuses on the
  private repository `SigursAgent/dashboard-pr-test`, which was made for this.
  Readable: the pull request search with `mergeStateStatus` and reviews, workflow
  runs, and commit statuses over REST. Refused: everything below `commits` in
  GraphQL, including `statusCheckRollup`, and the check runs over REST. The
  dashboard therefore reads runs and commit statuses with two requests per pull
  request.
- **No commit status looks like a running one:** GitHub answers `pending` with
  `total_count` 0.
- **"ready" needs proof.** The check state starts as unknown, and every missing or
  new value from GitHub ends in "status unknown".
- **Status icons without words** (owner request) need eight different shapes, so
  the theme got `conflict`, `comment`, `clock` and `draft` (version 1.1.0).
- **The title is outside the refreshed part.** The list scrolls inside
  `.prs-body`, which stays in place when a refresh replaces its content, so the
  scroll position survives without a change to `app.js`.
- **Logs and messages** use fixed sentences, status codes and network errors, never
  text from GitHub, repository names or the token.
- **Accepted risks.** Everyone who can open the page can read private titles and
  repository names in its source. A leaked token can read pull requests, workflow
  runs with their logs and statuses of all repositories of its owner.
- **Not covered:** private repositories of accounts other than the token's owner.

### Post-plan: Router health removed (owner request, OpenSpec change `panel-polish`)

- **Router health is gone**, with its fragment and the two `/rest/system/` requests:
  its CPU load and memory are available as SNMP host metrics, if a status check for
  the router has SNMP on. Model, RouterOS version, uptime and temperature are no
  longer shown.
- **Internet took its place**, with wifi clients beside Internet and new devices.
  The grid's last row takes all spare height, so opening the client list resizes
  no other panel.
- **The tiles' "a poll has landed" signal** came from the health data and is now
  `Panel.Polled`.
- **"Electricity" is titled "Electricity cost"**; the fragment and config keys keep
  their names.

### Post-plan: icons served by the dashboard (owner request, OpenSpec change `cached-link-icons`)

2026-12-23. Owner: *"Top bar icons don't load sometimes - or they take longer to
load than other parts of the page."* The browser fetched each icon from its own
site, 160-290 ms against 21 ms for the page.

- **Copies in Postgres** (`link_icons`), fetched by `internal/icons` in the
  background and served as `/icons/<SHA-256 of the image>`. A new image gets a new
  URL, so browsers keep each one for a year. The page never waits for a fetch.
- **Without a copy the icon's own address is used**, as before. Which icons that
  concerns is in the README.
- **SVG is never copied:** it can contain scripts, which would run with the
  dashboard's rights when somebody opens the icon itself.
- **The target address is checked when connecting**, after name resolution, so
  redirects and changing names cannot get around it. Refused: loopback, link-local,
  unspecified and multicast. Redirect targets get no `Referer`.
- **Logs** name the host and a fixed reason, never the icon's address or Go's error,
  because both can contain a secret.
- **Icons that failed before `app.js` ran** stayed blank. The script now loads them
  again, and a second failure gives the letter badge. Icons no longer load lazily.
- **`app.js` line budget** raised from 450 to 460; the file has 456 lines.
- **Accepted risks.** Anyone who can open the page can make the server send a GET to
  a private address, its own database host included, as with status checks. Only an
  image comes back to the page. An image that only the server can reach becomes
  visible to everybody who can open the page. IPv6 metadata addresses in private
  ranges are not refused.
- **Checked in Chromium** in a container, against a temporary stack, including a
  working SVG without a size: it keeps its image.

### Post-plan: no gap above wifi clients in two columns (owner request, OpenSpec change `fix-two-column-gap`)

2026-12-24. Owner: *"When the screen is vertical, there is empty space between
Pull Requests and Wifi Clients sections"* (the two-column layout).

- **Cause:** wifi clients shared a grid row with Internet, so it waited for the
  end of checks and electricity. With a longer left column those two were
  stretched instead.
- **`.right-col` wraps the right column's panels.** It is a box only from 801 to
  1100 px and `display: contents` otherwise, so the other layouts are unchanged.
- **Source order:** new devices now comes before wifi clients for the keyboard
  and screen readers. On phones `order` keeps the old visual order.
- **Checked in Chromium** in a container, against a temporary stack.

### Post-plan: summary tiles removed (owner request, OpenSpec change `remove-summary-tiles`)

2026-12-27. Owner: *"I feel like the 4 quick info tiles are duplicate information
on that page."*

- **The tiles and `/fragment/tiles` are gone:** the panels show the same values.
  The up/total count of the checks moved to the Status checks title, red when a
  check is down. As before, an unknown check counts as up.
- **`Panel.Polled` is gone** with the poller's `lastPoll`; only the tiles used them.
- **The top bar has one frame:** its short links and search field lost their
  outlines, in `app.css` only. The `night-city` theme is unchanged.
- **`main` always extends 0.6rem into the gap above it** (above 800 px). It scrolls
  and therefore clips, and panels are now its first row: their edit controls and
  "last updated" notes stick out above it.
- **The "last updated" note of Status checks is on the panel's bottom line:** with
  the count the title leaves no room beside it in a narrow column.
- **Checked in Chromium** in a container, against a temporary stack.

### Post-plan: screenshots and layout checks (owner request, OpenSpec change `visual-check`)

2026-12-27. Checking a UI change by eye took long, mostly waiting for the "last
updated" notes and writing mock data again.

- **`./build.sh visual`** starts its own compose project with `mockapi` and
  `tools/visual/seed.sql`, takes 16 screenshots and runs the layout checks.
- **The notes appear at once:** Chromium's virtual time moves the page's clock and
  timers 200 s ahead while every fragment request is blocked. `app.js` is unchanged.
- **Known defect:** at 1101 px the "Cheapest" table is wider than its panel. It is
  listed in `KNOWN` in `check.py` and does not fail the run. The change that fixes it
  must remove the entry, otherwise the run fails.
- **Not in `all` or CI:** the main result is images for a person, and the browser
  image is 850 MB. `scan` covers that image when it exists.

### Post-plan: three columns from 1280 px (owner request, OpenSpec change `narrow-column-layout`)

2026-12-27.

- **Two columns up to 1279 px, three from 1280 px.** Just above 1100 px three columns
  broke todo titles inside words and made the "Cheapest" table wider than its panel.
  1280 px is the first width at which even the longest table text stays in the panel.
- **Edit mode hides the sparkline of the status checks**, at every width: check names
  broke after a few letters beside the edit controls, on phones too.
- **`KNOWN` is gone from `check.py`**, with the defect it listed: every defect now fails
  `./build.sh visual`. It takes 20 screenshots, with 1279 and 1280 px in place of 1101 px.

### Post-plan: refresh button for the pull requests (owner request, OpenSpec change `refresh-pull-requests`)

2026-12-27.

- **`POST /prs/refresh`** waits for the poll and answers 303 to `/`. The script then
  updates only the panel; without JavaScript the page loads again.
- **One poll at a time.** The timer and the button share one mutex, so a click during a
  poll waits for that one.
- **10 seconds between a poll and a manual one**, because the page has no login and
  GitHub's hourly limit is shared by all tokens of the owner. The pause GitHub asks for
  applies too.
- **Accepted risk.** Somebody on the network who asks all the time can still use up the
  hourly limit when many pull requests are open.
- **The theme got `refresh`** (version 1.2.0). `app.js` line budget raised from 460 to
  480; the file has 477 lines.

### Post-plan: a version for every build (owner request, OpenSpec change `build-version`)

2026-12-27.

- **`YYYY.MM.DD-<short hash>-<run number>`**, for example `2026.12.28-0a1b2c3-57`: CI
  computes it from the commit's UTC date, its hash and the workflow's run number. It is
  on the about page and is the tag on GHCR, next to `latest`.
- **The `VERSION` file is gone.** `build.sh`, the Dockerfile and `compose.yaml` take the
  version from `VERSION` in the environment; without it everything is `dev`.
- **Smoke check 5 requires the version** on `/about`, because the linker ignores a wrong
  `-X` path silently.
- **Tags of one day do not sort by build**, because the hash comes before the number.

### Post-plan: a daily build number (owner request, OpenSpec change `daily-build-number`)

2026-12-27.

- **The version ends with the build's number of the UTC day**, for example
  `2026.12.28-0a1b2c3-2`, instead of the workflow's run number.
- **CI counts first-parent commits** with the built commit's UTC date: one merge is one
  build. The checkout fetches the full history for this.
- **`2026.12.27-6d13105-40` stays published**, so later builds of that day have lower
  numbers.

## Proposed

- Refresh the Trivy DB cache occasionally: `podman volume rm trivy-db`
  forces the next `./build.sh scan` to download a fresh database (the
  cached DB ages between runs; trivy also refreshes on its own schedule).
- No dependencies outside the approved stack were needed in this phase;
  the workaround column stays empty.

## Blocked

- (none — every phase through 9 passed its check)

## Out of scope ideas

- login, Wake-on-LAN, notifications, per-client traffic, ping (ICMP) checks (PLAN.md §1).

## Owner must check by hand

- **Todos panel (post-plan).** Verified with tests only, never in a
  browser. After deploying: create/edit/delete a todo, toggle ✓/↺, drag
  reordering in edit mode (⠿ handles appear), the "Show completed (n)"
  disclosure and its edit-mode reveal, the urgency colours (overdue/today
  red, ≤3 days yellow, beyond green), and export → import round trip —
  plus the stale-export case: import JSON **without** a `todos` key must
  leave the todos in place.
- **Visual look (all phases).** The page was checked in headless Chromium and
  Firefox (`ui-refresh`), never in Safari or on a real phone. Run `./build.sh up` and open
  http://localhost:8080: Tokyo Night theme, the §7 layout (bookmarks
  grid, checks + electricity, wifi beside internet and new
  devices), edit mode (✎), drag-to-reorder, the search box (`/` focuses
  it), icon fallbacks, the ⓘ about page, and the one-column collapse
  under 800 px. `./build.sh down` when done.
- **Pull request panel on real data (`github-prs-panel`).** Tested against made-up
  data only; the token check above used the real API. After deploying with the token
  of `Sigurs`, compare the panel with GitHub once, including a private repository,
  and check that the README's link fills in the form.
- **Host metrics on real devices (`snmp-host-metrics`).** Tested against
  net-snmp in containers only. Follow the README's "Host metrics over SNMP" on
  one Raspberry Pi, Unraid, MikroTik, Arch and Ubuntu machine each, and compare
  the values with `top`, `free` and `df` there (on the router with
  `/system/resource/print`).
- **Real-router check (phase 6).** Everything MikroTik was tested against
  the mockapi fixtures, never a real router. To check against yours:
  1. Create the read-only user on the router (README.md — the two commands
     are marked "check against the docs").
  2. `cp config.example.yaml config.yaml` and set `mikrotik.base_url` and
     `mikrotik.user` (password via the env var the example names). With a
     self-signed certificate set `insecure_skip_verify: true` or `ca_file`.
     Set `wifi_source` to what your router actually runs (`wifi`,
     `wireless` or `capsman`).
  3. `set -a; . ./.env.local; set +a` then run the dashboard (or
     `./build.sh up` with the real values in `config.compose.yaml`).
  4. Confirm on the page: Internet rates non-zero and moving, public IP
     yours, wifi rows named and sorted, and one `mikrotik poll ok=true` log line per
     cycle. If a panel shows "—", the field reference may need another
     look at your RouterOS version's answers.
- **§9 config example (phase 05b).** `config.example.yaml` is no longer
  the exact PLAN.md §9 example: it carries the owner-approved optional
  line `websearch_url: "${SEARXNG_URL}"` (with its comment). Decision
  needed: update PLAN.md §9 to match the example, or leave the plan as
  the historical spec. (The code, the example and the README are
  consistent either way.)
- **The deployment files (owner's, untracked).** `compose.deploy.yaml`
  and `config.deploy.yaml` are the owner's real-deployment stack — not
  part of the PLAN §10 test stack, not committed, and untouched by every
  phase. The owner runs them per the README/handoff:
  `set -a; . ./.env.local; set +a` then
  `podman-compose -f compose.deploy.yaml up -d --build`. Two deliberate
  choices to be aware of: `insecure_skip_verify: true` (home routers
  usually ship a self-signed certificate — switch to `false` plus
  `ca_file` for real verification) and `MIKROTIK_URL` must be the host
  only, **without** a `/rest` suffix (the client appends `/rest/...`
  itself). Both stacks bind host port 8080, so run one at a time.