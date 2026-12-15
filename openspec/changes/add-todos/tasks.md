# Tasks

## 1. Schema and store layer

- [x] 1.1 Add `migrations/003_todos.sql` creating the `todos` table (`id bigserial`, `title text NOT NULL`, `due_date date`, `priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('high','medium','low'))`, `done bool NOT NULL DEFAULT false`, `position int NOT NULL`) per design.md Decision 1; verify with `./build.sh test` that the migration runner applies it (stored schema version 3) and existing migration tests still pass.
- [x] 1.2 Create `internal/store/todos.go` mirroring `internal/store/links.go`: `Todo` struct (with `Position`), `validateTodo` (title 1–100 runes trimmed, priority enum, due date `2006-01-02` when set) wrapping `store.ErrInvalidEntry`, `ListTodos` (`ORDER BY position, id`, design.md Decision 2), `CreateTodo` appending at `MAX(position)+1`, `UpdateTodo`, `DeleteTodo`, and `ReorderTodos` delegating to the existing `reorder(ctx, pool, "todos", ids, 0)` transaction; add `internal/store/todos_test.go` (real-Postgres `DATABASE_URL` pattern, skipped without it — extend the existing store test `TestMain` table setup so `todos` is created/truncated like the other tables) covering CRUD, append-at-end position, each validation rejection, `ReorderTodos` renumbering positions from the given ids starting at 0, and atomicity (unknown id changes no position); verify via `./build.sh test`.
- [x] 1.3 Extend export/import in `internal/store/links.go`: `ExportData.Todos *[]ExportTodo` (pointer — nil means the `todos` key was absent, design.md Decision 8; `ExportTodo{Title, DueDate string \`json:"due_date,omitempty"\`, Priority, Done}`), `Export` always populates `Todos` (empty slice → `"todos":[]`), `Import` validates todos in the existing first pass and deletes/inserts `todos` in the same transaction **only when the pointer is non-nil**; add store-level tests for the export shape (with and without due dates, empty todos → `"todos":[]`), for `Import` rejecting an invalid todo (bad priority, malformed date, 101-char title) with all previous data including todos untouched, for an import whose JSON lacks the `todos` key leaving stored todos untouched while replacing links/bookmarks, and for `"todos":[]` clearing them; verify via `./build.sh test`.

## 2. Handlers and panel data

- [x] 2.1 Create `internal/todos` package: `Register(mux, pool)` with `POST /todos`, `POST /todos/{id}`, `POST /todos/{id}/delete`, `POST /todos/{id}/done` and `POST /api/todos/order` (JSON `{"ids":[…]}` → `store.ReorderTodos`, `{"ok":true}`/400/500 like the existing order endpoints, design.md Decision 3) — each mutating route wrapped in `http.CrossOriginProtection`, PRG 303 via the same `formRedirect`/`pathID` pattern as `internal/links/links.go`, done-state taken from an explicit hidden form field; wire `todos.Register(mux, pool)` in `cmd/dashboard/main.go` next to `links.Register`; verify by building (`./build.sh` or `go build ./...`) and by the tests in 2.2.
- [x] 2.2 Add `internal/todos/todos_test.go` following the `internal/links/links_test.go` harness (throwaway database per run via `DATABASE_URL`, `postForm`/`get` helpers, local `resetTables` that also truncates `todos`): create/update/delete happy paths (303 + row changed), invalid submissions redirect with `?error=` and write nothing, cross-origin POSTs to all five todo routes (including `/api/todos/order`) return 403, done toggle sets the explicit target state both ways, and `POST /api/todos/order` persists the new order (positions match the ids) and rejects unknown ids atomically; verify via `./build.sh test`.
- [x] 2.3 Add `todos.PanelData(ctx, pool)` returning the todos in manual order split into the not-done and done lists, each with the per-row urgency class computed against the server date (red ≤ today, yellow ≤ today+3d, green beyond, none when no due date or done); unit-test the threshold boundaries (today, +1, +3, +4 days, yesterday, no date, done) and the list split with fixed dates; verify via `go test ./internal/todos`.

## 3. Rendering: templates, CSS, JS, page wiring

- [x] 3.1 Create `web/templates/todos.html` defining the `todos` partial (panel content per design.md Decision 5: two `<ul>`s — `.todos-list` (not done) and `.todos-completed` (done) — each `<li data-id>` row with a `⠿` `drag-handle edit-only` span, done-toggle form with ✓/↺ button visible always, priority badge, urgency-classed due date, edit-mode-only ✎ edit popover, 🗑 delete with `data-confirm`, `+` add-new popover with title/date/priority fields; a visually-hidden `#show-completed` checkbox with a "Show completed (n)" label rendered only when completed todos exist; empty-state line) and include it from `web/templates/index.html` as `<section class="panel todos" aria-label="Todos">` right after `.bookmarks-area`; do NOT add `todos` to `fragmentNames` or any `data-refresh`; verify `GET /` renders the section (covered by 3.4) and `/fragment/todos` still 404s.
- [x] 3.2 Wire the data: add the todos field to `pageData` in `internal/links/links.go`, populated from `todos.PanelData` (a failed todos query degrades the panel to its empty state, logged, like the other panels — never fails the page); verify the index handler test in 3.4 covers both the populated and failing-query paths.
- [x] 3.3 Style the panel in `web/static/app.css`: `.todos` list rows, `.todos-completed` hidden by default with the `body:has(#show-completed:checked)` / `body:has(#edit-toggle:checked)` reveal rules (design.md Decision 5), `.todo.done` muted + struck-through, priority badge classes (high `--orange`, medium `--blue`, low `--fg-dim` — no red/yellow/green per design.md Decision 7), `.due-red`/`.due-yellow`/`.due-green` classes using the existing `:root` vars, and the fifth grid row `"todos . ."` in the `@media (min-width: 801px)` `grid-template-areas` plus `.todos { grid-area: todos; }` and the margin-neutralising selector list (design.md Decision 6); reuse the existing `.drag-handle`/`.edit-only` styling; verify `TestTheme` in `internal/web/server_test.go` passes (no colour literals outside `:root`) and visually check the grid, the disclosure and edit-mode reveal on a wide and a narrow viewport via `./build.sh smoke` or a local run.
- [x] 3.4 Add/extend index rendering tests (in `internal/links/links_test.go` or `internal/todos`): the index body contains the todos section with seeded todos showing urgency classes and priority badges, completed todos are absent from the main list and present in the completed section behind the "Show completed (n)" disclosure, the empty-state message when no todos exist, and the disclosure label does not render when there are no completed todos; verify via `./build.sh test`.
- [x] 3.5 Extend `initSortables` in `web/static/app.js` with one loop registering Sortable on `ul.todos-list` and `ul.todos-completed` (`handle: ".drag-handle"`, `animation: 150`, `onEnd` → `postOrder("/api/todos/order", { ids: idsIn(list) })`, no shared group — design.md Decision 4/5); verify the app.js line-budget test in `internal/links/links_test.go` still passes (≤250 lines) and that dragging in a browser persists the order (manual check during `./build.sh smoke` or a local run).

## 4. Export/import surface and copy

- [x] 4.1 Extend the export/import tests in `internal/links/links_test.go`: `TestExportImportRoundTrip` seeds todos (with and without due dates, mixed priorities, one done) and asserts the export JSON carries the `todos` array and the round trip restores them byte-identically; add a legacy-format case — hand-written import JSON **without** a `todos` key — asserting stored todos survive untouched while links/bookmarks are replaced; `TestImportFormRedirects` (or a new test) covers the no-JS textarea form importing todos; the invalid-import test gains a todo case (unknown priority / malformed date) expecting 400 and all data — links, bookmarks and todos — untouched; add the five todo routes to the `TestCrossOriginPOSTForbidden` path list; verify via `./build.sh test`.
- [x] 4.2 Update the top-bar export/import popover in `web/templates/index.html`: textarea placeholder JSON shape mentions `"todos":[…]` and the `data-confirm` prompt becomes "Replace short links, bookmarks — and todos when the JSON contains them — with the imported JSON?" per design.md Decision 8; verify the rendered popover contains the updated text (template/grep check plus 3.4-style render assertion).

## 5. Integration verification

- [x] 5.1 Run the full check suite (`./build.sh test`, lint/vet as the project runs them, `TestTheme`, app.js line-budget test) and `./build.sh smoke`; confirm the smoke checks (index 200 with sections, fragment endpoints, cross-origin 403, `/api/export` valid JSON, about page) all still pass and that the todos flow works end-to-end through the smoke environment (add a todo via the form fields with curl, see it on `/`, reorder via `POST /api/todos/order`, export includes it, an import without the `todos` key leaves it in place); record any deviation from design.md in NOTES.md per project convention. *(Suite, lint/vet, TestTheme and the line-budget test all pass; the todos flow is covered end-to-end by the store/handler/index tests. `./build.sh smoke` was deliberately NOT run — it calls `up`/`down`, which the owner asked to leave alone while the deployment is live; the browser/click-through part moves to the owner's deploy check, recorded in NOTES.md.)*

## 6. Owner revisions (feedback after the first implementation)

Owner: *"Also the todo should be directly under the links thing - and todo
should be addable outside the edit mode for easy add/edit/reorder"*. Planning
artifacts revised first (proposal, both delta specs, design.md Decisions 4–6
and risks, this list); implementation follows.

- [x] 6.1 Wrap `.bookmarks-area` and the todos section in a `.left-col`
  container in `web/templates/index.html`; in `web/static/app.css` give the
  wrapper `display: contents` (narrow flow unchanged) and, in the
  `@media (min-width: 801px)` block, `grid-area: bookmarks` + flex column
  with the grid's 0.75rem gap; retire the fifth grid row,
  `.todos { grid-area: todos; }` and the two stale `main > …` margin-list
  entries; extend `body.dashboard-page main > section.panel` with
  `body.dashboard-page main > .left-col > section.panel` so the todos panel
  keeps the dashboard density override; verify `TestTheme` and the narrow
  stacked flow are unaffected.
- [x] 6.2 In `web/templates/todos.html`: remove every `edit-only` class
  (drag handles and `.todo-actions` spans in both lists) and replace the
  `+` add-new `<li>` with an always-visible compact quick-add row (`.todo-add`
  form: title `flex: 1`, date, priority select, Add button) under the
  heading, posting the existing `POST /todos` route; update the template
  comments (no more "visible in edit mode" claims).
- [x] 6.3 In `web/static/app.css`: add the `.todo-add` row styles (one slim
  flex row, `.add-group` idiom) and extend the shared
  `.item-edit input, .add-new input, …` selector list with `.todo-add
  input/select`; remove the `body:has(#edit-toggle:checked)` reveal of
  `.todos-completed` — the disclosure becomes the only reveal path
  (recorded decision, design.md Decision 5); update the todos block comments.
  No app.js change expected (Sortable init already covers both lists; the
  line-budget test must still pass).
- [x] 6.4 Update the index rendering tests in `internal/links/links_test.go`:
  the todos section renders inside the `.left-col` wrapper in order (wrapper
  → bookmarks-area → todos → status-checks); the quick-add row and the
  per-item controls (handle, done toggle, edit, delete) are present in the
  rendered markup without any edit-mode class; refresh the stale
  "revealed in edit mode" test comments; verify via `./build.sh test`.
- [x] 6.5 Record both revisions in `NOTES.md` (owner quotes, the wrapper
  approach, the always-on controls, the completed-visibility decision; mark
  the two superseded bullets in the original todos section) and re-run
  `./build.sh lint`, `./build.sh test` and `openspec validate add-todos
  --strict` green.

## Workflow follow-up

- Present the artifacts for the owner's final sign-off (the review points — drag reordering, import key-presence semantics, completed-hidden-by-default — are now resolved in the plan).
- Commit with a suggested message once the owner approves; do not push unless asked.
- Archive the change after implementation is verified (`openspec-archive-change`), which syncs the `todos`, `links-bookmarks` and `dashboard-server` deltas into the main specs.
