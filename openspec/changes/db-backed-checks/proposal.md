# Proposal

## Why

Status checks can only be changed by editing the YAML config file and
restarting the container — the owner wants to add, edit, delete and reorder
checks from the web UI: "no more yaml need for this". The database is
already the store for check results, so making it the store for the check
definitions too keeps one source of truth and lets the UI own the whole
lifecycle.

## What Changes

- New **`checks` table** via a new embedded migration (`migrations/004_checks.sql`):
  `name` (unique — the identity key that `check_results` already references),
  `type` (http/tcp/ssh), `target`, `group`, `interval`, `timeout`,
  `expect_status`, `tls_skip_verify`, `private` and `position` (manual drag
  order, the same column the links/todos tables use).
- **Startup seeding**: the YAML `checks` from the config file are imported
  into the `checks` table once at startup — insert only the names that do
  not exist yet. After that the **database is the source of truth**: a check
  removed from the YAML stays in the DB (deleting it is done in the UI).
  `config.example.yaml` keeps its `checks` section as documentation of the
  seed format, and config validation still rejects malformed seed entries.
  The owner's deployed `config.deploy.yaml` (one check named "Dashboard")
  seeds unchanged.
- **BREAKING (internal API)**: the scheduler
  (`internal/checks` `Start`) and the panel (`PanelData`) no longer take a
  `[]config.Check`; they read the check list from the database. The
  scheduler becomes a **reconciler**: it loads the checks from the DB and
  starts/stops one goroutine per check when the set or a check's definition
  changes; CRUD handlers signal a reload, and a deleted or changed check's
  goroutine stops via context cancellation. Per-check run/store/log behavior
  (interval, timeout, result row, wide-event log line) is unchanged.
- **Panel** (`web/templates/checks.html` via `PanelData`): reads its checks
  from the DB. Results stay keyed by check **name** in `check_results`, so
  history, uptime and sparklines survive the migration untouched. Deleting a
  check leaves its history rows to the existing 7-day retention job;
  renaming a check orphans its old history under the old name (accepted —
  the rows age out via retention).
- **Web UI**, same patterns as shortlinks: an edit-mode add form, a per-check
  ✎ popover (name, type, target, group, interval, timeout, expect status,
  TLS skip verify, private), 🗑 delete with `data-confirm`, and drag reorder
  via a new `POST /api/checks/order` endpoint (SortableJS is already wired
  in `web/static/app.js`). Form POSTs follow the existing PRG + `?error=`
  validation pattern and are wrapped in `http.CrossOriginProtection`.
  Because the checks panel is a live `/fragment` section, fragment refresh
  is paused while edit mode is on, so a swap cannot clobber an open form.
- **Validation** (store level, `ErrInvalidEntry`): name 1–100 chars and
  unique; type one of http/tcp/ssh; http targets must be `http`/`https`
  URLs (rejecting `javascript:`-style schemes, the same rule links use);
  tcp/ssh targets must be `host:port`; interval/timeout must parse as
  durations (defaults 30 s / 5 s); `expect_status` 0 (unset) or 100–599.

Explicit non-goals (flagged for owner review):

- No export/import of checks — `/api/export` and `/api/import` keep their
  current shape (shortlinks, groups, todos).
- No live "preview" of a check when adding it — the check runs on its
  interval after it is saved.
- Renaming is allowed but does not carry history over (see above).
- The config file's `checks` section is never edited at runtime and is not
  re-read after startup seeding.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `status-checks`: the "Check scheduling" requirement changes (checks come
  from the database; the scheduler reconciles the running set against the
  stored list); the "Status checks panel" requirement changes (checks read
  from the DB); new requirements for config seeding, check management UI
  (add/edit/delete/reorder) and check validation.
- `data-store`: new requirements for the `checks` table migration (applies
  to fresh and existing databases) and the check-list store queries
  (list/create/update/delete/reorder with `ErrInvalidEntry` validation).

## Impact

- `migrations/004_checks.sql` (new), `internal/store/checks.go` (check-list
  CRUD + reorder + seed function beside the existing result queries).
- `internal/checks/checks.go`: `Start` becomes a DB-backed reconciler with a
  reload signal; `internal/checks/panel.go`: `PanelData`/`UnknownPanel`
  drop the `[]config.Check` argument (degradation falls back to the config
  list when the DB read fails, keeping the current unknown-dot behavior).
- New `internal/checks/web.go` (handlers, mirroring `internal/todos`),
  registered from `cmd/dashboard/main.go`; seeding runs there too, before
  the scheduler starts. `internal/links` index/fragment data loses the
  `cfg.Checks` argument to `PanelData`.
- `web/templates/checks.html` (edit controls + add form),
  `web/static/app.js` (checks drag wiring + pause fragment swap in edit
  mode; file stays within its 250-line budget, currently 218),
  `web/static/app.css` (small additions for the new controls, colours via
  `:root` variables only).
- Tests beside the code, following the existing real-Postgres pattern
  (`DATABASE_URL`, skipped without it): store CRUD/validation/reorder/seed,
  scheduler reconcile start/stop/change, handler CRUD + cross-origin +
  validation errors.
- No new dependencies, no CSP change, no config-key change.