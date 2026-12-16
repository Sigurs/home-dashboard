# Tasks

## 1. Database: checks table and store queries

- [x] 1.1 Add `migrations/004_checks.sql` creating the `checks` table per design Decision 1 (unique name, type CHECK, `grp`, text interval/timeout with defaults, position) and verify via `./build.sh test` that the existing migration tests pass against fresh and pre-existing databases (schema version 4).
- [x] 1.2 Add the check-definition queries to `internal/store/checks.go`: `Check` struct, `ListChecks` (position, id order), `CreateCheck` (append position), `UpdateCheck`, `DeleteCheck` (leaves `check_results` untouched), `ReorderChecks` (reuses the shared `reorder` transaction) and `SeedChecks` (insert-only by name, `ON CONFLICT (name) DO NOTHING`) — with `validateCheck` wrapping `ErrInvalidEntry` (name 1–100 runes, type allowlist, http target = http/https URL, tcp/ssh target = `host:port`, durations parse, expect_status 0 or 100–599). Verify with new store tests in the existing real-Postgres pattern: list order, append position, atomic reorder rollback on unknown id, seed skips existing names, delete keeps history rows, and every validation rule (bad name, duplicate name, `javascript:` target, bare host for tcp, bad duration, expect_status out of range).
- [x] 1.3 Add the seeding tests for `SeedChecks` against the owner's deployed shape (a single check named "Dashboard" with no group) and verify restart idempotency: seeding twice inserts nothing the second time and never overwrites an edited row.

## 2. Scheduler reconciler

- [x] 2.1 Rework `internal/checks/checks.go`: `Start(ctx, pool, reload)` (no `[]config.Check`) runs a reconciler goroutine holding `map[string]*checkRun` with per-check child contexts; reconcile starts missing checks, cancels removed ones and restarts checks whose definition changed; keep the existing run/store/log behavior and wide-event lines verbatim. Update the package doc comment (checks are DB-backed, seeded from config). Verify by adapting `TestSchedulerRunsAndStopsOnCancel` in `db_test.go` to seed checks into the DB, plus new tests: a check created via the store starts running and writes results without a restart; a deleted check stops (no new rows); an edited target/interval takes effect; all goroutines still stop on context cancel — run under `-race` via `./build.sh test`.
- [x] 2.2 Verify the reload signal path: a non-blocking send on the buffered channel triggers an immediate reconcile, and the slow safety ticker (design Decision 3) converges the set even without a signal. Cover with a test that mutates the DB directly (bypassing handlers) and observes convergence after the safety tick or an explicit signal.

## 3. Panel

- [x] 3.1 Change `internal/checks/panel.go`: `PanelData(ctx, pool)` reads `store.ListChecks` itself; `panelFrom` takes `[]store.Check`; `UnknownPanel(checks)` keeps its signature and `pageData` in `internal/links/links.go` falls back to `UnknownPanel(cfg.Checks)` when the DB read fails. Verify by updating `TestUptimeAndPanelData` to seed checks into the DB (history keyed by name from before still renders — uptime %, grouping, sparkline, private flag assertions unchanged) and adding a degradation check that a failed check-list read yields unknown dots, not an error.

## 4. Web UI handlers

- [x] 4.1 Add `internal/checks/web.go` mirroring `internal/todos`: `Register(mux, pool, reload)` with `POST /checks`, `POST /checks/{id}`, `POST /checks/{id}/delete` (PRG 303, `?error=` only for `ErrInvalidEntry`, local `formRedirect`/`pathID` copies) and `POST /api/checks/order` (`{"ids":[…]}` → `ReorderChecks`), every mutating route wrapped in `http.CrossOriginProtection`; successful mutations send the reload signal. Verify with handler tests in the existing pattern: create/update/delete happy paths, duplicate-name and bad-target rejections surfacing as `?error=` redirects, order endpoint 200/400, and a cross-origin POST answered 403 with nothing stored.
- [x] 4.2 Wire it up in `cmd/dashboard/main.go`: `store.SeedChecks` after `SeedIfEmpty`, `checks.Start(ctx, pool, reload)` before the mux is built, `checks.Register(mux, pool, reload)` next to `todos.Register`; drop the `cfg.Checks` argument from the `PanelData` call site. Verify with a build plus the existing index/fragment handler tests passing (`./build.sh test`).

## 5. Templates and front-end

- [x] 5.1 Extend `web/templates/checks.html`: `data-id` on each check `<li>`, `⠿ drag-handle edit-only`, ✎ `details.item-edit` popover with the full edit form (name, type select http/tcp/ssh, target, group, interval, timeout, expect status, TLS skip verify and private checkboxes), 🗑 delete form with `data-confirm`, and the edit-mode add form — following the shortlinks markup in `web/templates/index.html`. Add only the genuinely new `app.css` rules (colours via `:root` vars). Verify with the existing template/theme tests (`TestTheme`) and a rendered-HTML assertion that the add/edit/delete forms appear and post to the right routes.
- [ ] 5.2 Extend `web/static/app.js`: Sortable init for `ul.check-list` posting to `/api/checks/order` inside `initSortables`, and the fragment-refresh loop skipping the swap while `document.body.classList.contains("editing")`. Verify `TestAppJSSizeBudget` still passes (≤ 250 lines) and, manually via the compose stack, that dragging reorders after reload and an open ✎ popover survives past a 30 s fragment cycle while edit mode is on. *(Code done, `TestAppJSSizeBudget` green at 236/250 and the reorder endpoint is integration-tested; the two manual browser checks await the owner's click-through.)*

## 6. Integration verification

- [x] 6.1 Run the full suite and lint: `./build.sh test` (with `-race`) and `./build.sh lint` green; then exercise the owner's upgrade path against a database seeded by the old config-only code: start the new binary with a `config.deploy.yaml`-style config, confirm the "Dashboard" check is seeded, keeps its pre-existing history (uptime/sparkline) on the panel, and a check added, edited and deleted through the UI takes effect without a restart. *(Verified 2026-12-16 against the live deployment: migration 004 applied to the existing DB, "Dashboard" up with 99.9% history, cross-origin POST → 403, probe check added → reconciler ran it → deleted, no restart.)*

## Workflow follow-up

- Archive the change with the `openspec-archive-change` workflow (syncs the `status-checks` and `data-store` deltas into the main specs) and commit with the midnight-UTC author/committer date per project convention.