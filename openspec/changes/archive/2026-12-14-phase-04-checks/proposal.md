# Proposal

## Why

Phase 4 of PLAN.md §11 row 4: "Status checks and panel". The config layer
(phase 2) already loads and validates `checks` from `config.yaml`, and the
schema (phase 2) already has `check_results`, but nothing runs the checks or
shows them. This is the first panel that answers "is my infrastructure up?".

## What Changes

- New `internal/checks` package with the three checkers (§6):
  - **http**: one GET; healthy = status 200–399 or the configured
    `expect_status`; records latency; for HTTPS also records the certificate
    expiry (from the TLS connection state); per-check `tls_skip_verify`;
    does not follow redirects to other hosts (implemented as: no redirects
    followed at all — 3xx is already in the healthy range).
  - **tcp**: dial and close.
  - **ssh**: dial TCP, read one line; healthy means the line starts with
    `SSH-`; never authenticates.
- Scheduler (`checks.Start`): each check runs in its own goroutine, default
  interval 30 s and default timeout 5 s (both already parsed per check in
  `internal/config`); every run inserts one `check_results` row and logs one
  line (name, ok, latency, error); all goroutines stop when the shared
  context is cancelled, wired into `main.go` like the retention job.
- Status dots (§6): green up; red down (hovering shows the error via the
  `title` attribute); yellow when the certificate expires in under 14 days
  or latency is over the slow threshold. The slow threshold (default
  1000 ms) is a constant in `internal/checks`, not a config key — recorded
  in NOTES.md.
- Panel data: `checks.PanelData(ctx, pool, checks)` returns the grouped
  latest results plus uptime % over 24 h, computed from `check_results`;
  rendered as a server-side `<section>` on the index page by the existing
  `internal/links` handler (html/template, no `fmt.Sprintf` HTML).
- Groups: checks with an optional `group` field are rendered under that
  group heading; ungrouped checks render first without a heading.
- Per check the panel shows: the dot, the name, the last latency and the
  24 h uptime %. The latency **sparkline is phase 7** — the panel is left
  ready for it (documented in the template), not built now.
- Store functions in `internal/store` (phase-2/3 pattern): insert one result
  row, latest result per check, uptime % per check over 24 h.
- Logging (§6 cross-cutting): one log line per check run.
- The index "panels arrive in later phases" placeholder drops "Status
  checks" from its list.
- `config.compose.yaml` gains checks that exercise the checkers against the
  local compose stack (tcp against `db:5432`, http against the dashboard's
  own `/healthz`) so `./build.sh up` stays healthy; `config.example.yaml`
  keeps the exact §9 example.
- No new Go dependencies (§3): `net`, `net/http`, `crypto/tls`, `context`,
  `time`, `log/slog` only; `go.mod` unchanged.

## Capabilities

### New Capabilities

- `status-checks`: the HTTP/TCP/SSH checkers, their scheduling, the
  `check_results` rows they write, the dot classification (green/red/yellow,
  14-day certificate rule, slow-latency threshold) and the grouped status
  panel data (dot, name, last latency, 24 h uptime %).

### Modified Capabilities

- `dashboard-server`: the index page now includes the server-rendered status
  checks panel (§7); the placeholder text no longer promises status checks
  in a later phase.

## Impact

- New files: `internal/checks/` (checkers, scheduler, panel data, tests),
  `internal/store/checks.go` (result queries).
- Changed files: `cmd/dashboard/main.go` (start the scheduler, pass the
  check list to the links handlers), `internal/links/links.go` (panel data
  in `pageData`), `web/templates/index.html` (checks section, placeholder
  text), `web/static/app.css` (dot + panel styles), `config.compose.yaml`
  (local checks), `NOTES.md`.
- No dependency changes; no behavior removed (`/healthz`, links panels and
  retention stay as they are).