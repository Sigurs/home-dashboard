# Design

## Context

See proposal.md — Why. Constraints observed in the current code:

- **Checks today are config-only.** `config.Check` (name, type, target,
  group, interval, timeout, expect_status, tls_skip_verify, private) is
  loaded and validated in `internal/config/config.go` (interval defaults
  30 s, timeout 5 s; type/duration/duplicate-name validation).
  `checks.Start(ctx, pool, cfg.Checks)` spawns one goroutine per check;
  `checks.PanelData(ctx, pool, cfg.Checks)` groups them for the panel.
  The package doc comment in `internal/checks/checks.go` states the
  config-only rule was a security choice ("must not let anyone aim requests
  at arbitrary hosts"); this change deliberately revisits that decision —
  the app is an unauthenticated LAN app and the owner accepts UI-editable
  checks (mitigations below).
- **Results are already keyed by name.** `check_results.check_name` is the
  join key for `LatestCheckResults`, `Uptime24h` and
  `RecentCheckLatencies`; the retention job deletes rows older than 7 days.
  Nothing else references check names (no FKs).
- **Store pattern**: plain functions over `*pgxpool.Pool`
  (`internal/store/`), validation errors wrap `store.ErrInvalidEntry`,
  migrations are embedded `migrations/NNN_name.sql` (latest `003_todos.sql`),
  and `store.reorder` (in `internal/store/links.go`) is the shared
  transactional renumber for `position` columns — it takes a fixed table
  name and an ids slice and rolls back on unknown ids.
- **Handler patterns**: `internal/todos` is the closest template — a small
  package with `Register(mux, pool)`, `http.CrossOriginProtection` on every
  mutating route, PRG 303 redirects via a local `formRedirect` (only
  `ErrInvalidEntry` messages are shown; others are logged and replaced by
  "database error"), a local `pathID`, and a `POST /api/todos/order`
  endpoint decoding `{"ids":[…]}`. `internal/links` owns the index page and
  the `/fragment/{name}` whitelist; the checks panel is the `"checks"`
  fragment with `data-refresh="30"` in `web/templates/index.html`.
- **Edit mode without JS**: `#edit-toggle` checkbox +
  `body:has(#edit-toggle:checked) .edit-only` CSS; `app.js` mirrors the
  state into `body.editing` for Sortable and hooks. `app.js` is capped at
  250 lines by `TestAppJSSizeBudget` (currently 218). CSP allows no inline
  scripts.
- **Panel degradation**: when the panel queries fail, `pageData` logs and
  renders `checks.UnknownPanel(cfg.Checks)` — unknown dots, page still
  works. The fallback currently has the config list in hand; after this
  change the DB is the only list source, so the degraded path needs a
  policy (Decision 5).
- Tests run against a real Postgres via `DATABASE_URL` (skipped without
  it); `internal/checks` already has `db_test.go` with a throwaway-database
  harness and `TestSchedulerRunsAndStopsOnCancel`.

## Goals / Non-Goals

**Goals:**

- The DB is the single source of truth for check definitions at runtime;
  the config file only seeds it, once, by name.
- The scheduler converges to the stored check list without restarts.
- UI controls reuse the established shortlinks/todos patterns exactly,
  staying within the app.js line budget and the no-inline-script CSP.

**Non-Goals:**

- No changes to the checkers themselves (HTTP/TCP/SSH run logic,
  classification, sparklines, retention).
- No export/import support for checks.
- No history migration or rename-carry-over.
- No per-check authentication or rate limiting (LAN app, owner decision).

## Decisions

### 1. Migration `004_checks.sql`

```sql
CREATE TABLE checks (
    id bigserial PRIMARY KEY,
    name text NOT NULL UNIQUE,
    type text NOT NULL CHECK (type IN ('http', 'tcp', 'ssh')),
    target text NOT NULL,
    grp text NOT NULL DEFAULT '',
    interval text NOT NULL DEFAULT '30s',
    timeout text NOT NULL DEFAULT '5s',
    expect_status int NOT NULL DEFAULT 0,
    tls_skip_verify bool NOT NULL DEFAULT false,
    private bool NOT NULL DEFAULT false,
    position int NOT NULL DEFAULT 0
);
```

- Column named `grp` in SQL (Go field `Group`): `group` is a reserved-ish
  word in some contexts; the links tables avoided the issue by not having
  one. Scoping the choice now keeps the store code clean (`"group"` would
  need quoting everywhere).
- `interval`/`timeout` stay text (e.g. `"30s"`), matching the YAML and
  `config.Check` strings; parsing stays where it is today (scheduler) and
  validation happens on write (Decision 4). Postgres `interval` would force
  a second format conversion for no gain.
- `name UNIQUE` is the identity: `check_results` keeps referencing it by
  name, and seeding keys on it (`ON CONFLICT (name) DO NOTHING`).
- `position DEFAULT 0` + the seed/reorder paths assigning explicit
  positions; the create path appends with
  `(SELECT COALESCE(MAX(position), -1) + 1)` like todos.

### 2. Seeding: insert-only by name, DB authoritative afterwards

`store.SeedChecks(ctx, pool, checks []config.Check)` runs in
`cmd/dashboard/main.go` right after `SeedIfEmpty` and before
`checks.Start`. Each config check is inserted with
`ON CONFLICT (name) DO NOTHING`, positions assigned in config order after
any existing rows. Rationale (owner-endorsed direction): insert-only keeps
the owner's deployed `config.deploy.yaml` (check "Dashboard") working
unchanged and makes restarts idempotent; overwrite-on-boot would silently
undo UI edits on every restart, and delete-on-drift would fight the owner's
"no more yaml" goal. **A YAML check removed from the config file stays in
the DB** — this is stated in the spec delta and in `config.example.yaml`
comments. The config file keeps its `checks` section and its validation
(`config.Load` rejects bad seed entries before seeding runs); the section
becomes documentation of the seed format plus the first-run source.

### 3. Scheduler becomes a reconciler with an explicit reload signal

`checks.Start(ctx, pool)` (no `[]config.Check`) spawns one long-lived
reconciler goroutine plus the existing per-check goroutines:

- State: `map[string]*checkRun` keyed by check **name**; each entry owns a
  cancellable child context (`context.WithCancel(ctx)`) and its ticker
  loop — the same loop body as today (`runAndStore`), unchanged.
- Reconcile: load `store.ListChecks`; start missing names (immediate first
  run, then per interval), cancel-and-delete removed names, and for a
  surviving name compare the full definition (target, type, interval,
  timeout, expect_status, tls_skip_verify) — on change, cancel the old
  goroutine and start a new one. A child-context cancel makes a deleted or
  edited check's in-flight run stop at its next ctx observation, matching
  the existing shutdown semantics.
- Trigger: a `chan struct{}` (buffered, capacity 1) passed to
  `checks.Register` (or a small `*checks.Scheduler` handle — implementer's
  choice, see tasks). CRUD handlers do a non-blocking send after a
  successful write; the reconciler also re-runs on a slow ticker (e.g. 60 s)
  so an external DB edit self-heals and a lost signal cannot wedge the set.
  Debouncing is inherent: the channel coalesces bursts, and reconcile is
  cheap (one SELECT + map diff).

Alternative considered: polling the DB every few seconds with no signal.
Rejected — a UI edit would take up to the poll interval to take effect,
and the signal channel is ~10 lines. Alternative considered: restarting the
whole scheduler per change. Rejected — it would cancel and immediately
restart every check, losing in-flight runs and log continuity.

### 4. Store: `internal/store/checks.go` grows the definition queries

Alongside the existing result queries: `Check` struct (mirrors the table,
`Group` field), `ListChecks`, `CreateCheck`, `UpdateCheck`, `DeleteCheck`,
`ReorderChecks` (reuses the shared `reorder` transaction with table
`"checks"`), `SeedChecks`, and a `validateCheck` wrapping
`ErrInvalidEntry`:

- name: 1–100 runes after trim (the `ValidateEntry` rule), uniqueness
  enforced by the DB constraint mapped to a friendly message;
- type: http/tcp/ssh (also CHECK'd in SQL — belt and braces, same as todo
  priorities);
- target: for http, `url.Parse` with scheme http/https and non-empty host
  (this is the links validation rule — it rejects `javascript:` and other
  script schemes; the config-file path never enforced target shape, but UI
  input must be); for tcp/ssh, `net.SplitHostPort` after adding a default
  — no: require explicit `host:port` (a bare host is ambiguous for tcp and
  meaningless for ssh);
- interval/timeout: `time.ParseDuration`, both non-empty;
- expect_status: 0 or 100–599.

Validation lives in the store (like `validateTodo`) so every write path —
handlers and any future import — is covered.

### 5. Panel: `PanelData` reads the DB; degradation falls back to config

`PanelData(ctx, pool)` calls `store.ListChecks` itself and feeds
`panelFrom` (which keeps its pure grouping logic, now over `[]store.Check`
ordered by position). `UnknownPanel(checks)` keeps its signature; when the
DB read fails, `pageData` degrades to `UnknownPanel(cfg.Checks)` — the
config list is still loaded in memory and is the best available guess at
"what should be on the panel"; this preserves today's degradation behavior
exactly. `pageData` no longer passes `cfg.Checks` on the happy path.
Renaming a check orphans its old history (accepted, documented in the
proposal); deleting leaves rows to the 7-day retention job — no FK, no
cascade, nothing to clean.

### 6. Web handlers: new `internal/checks/web.go`, registered from main

Mirrors `internal/todos` exactly (small local copies of `formRedirect`,
`pathID`, `writeJSON` — the packages deliberately don't share helpers):

- `POST /checks` (create), `POST /checks/{id}` (update),
  `POST /checks/{id}/delete` — PRG 303 + `?error=`, all wrapped in
  `http.CrossOriginProtection`;
- `POST /api/checks/order` — `{"ids":[…]}` → `store.ReorderChecks`;
- every successful mutation sends the reload signal (Decision 3).

`checks.Register(mux, pool, reload)` is called from `main.go` next to
`todos.Register`; `internal/links` keeps owning the index page and passes
nothing but the pool/context to `PanelData`.

### 7. UI: edit-mode controls in `checks.html`, three small app.js lines' worth

- `web/templates/checks.html`: each `<li class="check">` gains
  `data-id`, a `⠿ drag-handle edit-only` span, a `<details class="edit-only
  item-edit">` ✎ popover with the full edit form (name, type select,
  target, group, interval, timeout, expect_status, tls_skip_verify and
  private checkboxes) posting to `/checks/{id}`, and a 🗑 delete form with
  `data-confirm` — the shortlinks markup pattern verbatim. An
  `edit-only add-new` item at the end of the ungrouped list (or after the
  groups) holds the add form posting to `/checks`. Type select: http/tcp/ssh.
  Checkboxes need no JS (they post `on`/absent); no `:has()` trick needed
  here because the controls are form-driven, not visibility-driven.
- `app.js` budget: one Sortable init for the checks lists inside the
  existing `initSortables` (~6 lines: `document.querySelectorAll("ul.check-list")`,
  `handle: ".drag-handle"`, `onEnd: () => postOrder("/api/checks/order", …)`)
  and one guard in the fragment-refresh loop that skips the fetch-swap
  while `document.body.classList.contains("editing")` (~2 lines). Total
  ~8–10 lines → ~228, within the 250 budget. The edit-mode pause is what
  keeps a 30 s fragment swap from clobbering an open popover; it applies to
  all fragments, which is consistent (todos already avoid the problem by
  not being fragments) and simpler than a checks-only exception.
- `app.css`: minimal — reuse `.edit-only`, `.item-edit`, `.drag-handle`,
  `.check-list`; only genuinely new rules (add-form row in the checks
  panel) are added, colours via `:root` vars (`TestTheme` enforces).
- The checks tile (up/total) keeps working untouched: it consumes
  `[]checks.CheckGroup`, which doesn't change shape.

### 8. Security posture change, stated plainly

The old config-only rule existed so an unauthenticated LAN app cannot be
driven to probe arbitrary hosts (SSRF-ish surface: the server will GET any
http(s) URL or dial any host:port an UI visitor submits). The owner
explicitly chose UI-editable checks; this is an LAN-only app behind the
owner's network, and the exposure is equivalent to what the owner themself
could do by editing YAML. Mitigations kept: scheme allowlist (no
`file:`/`javascript:`), CrossOriginProtection on all mutating POSTs, no
redirect-following, per-check timeouts. Left open and flagged for the
owner: no per-user authz (anyone on the LAN can edit checks, as they can
already edit bookmarks) and no blocklist of internal addresses — an
intentional simplification for a home LAN dashboard, recorded here so it
is a decision, not an oversight.

## Risks / Trade-offs

- [A UI user can aim the server at internal hosts (SSRF surface grows)] →
  Owner decision for a LAN app; scheme allowlist + timeouts retained;
  recorded in Decision 8. If this ever matters, the mitigation is an
  internal-address blocklist in `validateCheck`.
- [Renaming a check orphans its history] → Accepted per owner direction;
  rows age out via retention within 7 days; the rename popover shows the
  name field pre-filled so an accidental rename is visible and reversible
  (renaming back reattaches the history).
- [Reload signal lost (channel full / handler crash between write and
  signal)] → The reconciler's slow safety ticker (Decision 3) converges
  anyway; worst case a change applies within one tick.
- [Concurrent reconcile vs in-flight run on edit] → Cancel-then-start with
  child contexts; a run that already passed its ctx check may still commit
  one result row — same accepted race as the existing shutdown path
  (documented in `TestSchedulerRunsAndStopsOnCancel`).
- [Migration order: seeding needs the table] → `store.Migrate` runs before
  `SeedChecks` in main; migration failure exits before any seeding, as
  today.
- [app.js growth] → ~10 lines planned vs 32 spare; the edit-mode fragment
  pause is deliberately generic instead of adding checks-specific JS.

## Migration Plan

Single deploy step: new binary + migration 004 apply automatically at
startup, then seeding imports the config checks (insert-only, so the
owner's "Dashboard" check lands with its configured values and keeps its
existing `check_results` history under the same name). Rollback: reverting
the binary leaves the `checks` table orphaned but harmless — the old code
never reads it, and `check_results` is untouched. No data migration, no
downtime considerations beyond the normal restart.

## Open Questions

- Whether the add form should live inside the checks panel (after the
  groups) or in the group headers as well — implementer's choice following
  the shortlinks pattern; does not change specs or tasks.
- Safety-ticker interval for the reconciler (60 s proposed) — tuning, not
  behavior.