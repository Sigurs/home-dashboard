# Proposal

> **Revised after the owner's feedback on the first implementation** (two
> changes, both owner-requested): the todos panel moves from a fifth grid row
> to a left-column wrapper so it sits **directly under the bookmark card**
> with no gap, and the todo **controls (add/edit/delete/reorder) work outside
> edit mode** — the panel is self-contained, the global ✎ toggle changes
> nothing in it. Details in design.md Decisions 5–6; the completed-todos
> disclosure becomes the only reveal path.

## Why

The dashboard already centralises quick links, bookmarks and live infrastructure
panels, but there is nowhere to keep the household's small to-dos. The owner
asked for simple todo functionality with due dates (colour-coded green → yellow
→ red by urgency) and priorities.

## What Changes

- New **todos panel** on the index page: each todo shows a title, an optional
  due date, a priority (high / medium / low) and a done state. The due date is
  colour-coded by urgency with fixed, non-configurable thresholds: **red** =
  overdue or due today, **yellow** = due within the next 3 days, **green** =
  further out; no due date renders neutral. Completed todos are hidden by
  default behind a "Show completed (n)" disclosure (plain checkbox + `:has()`,
  no JS) and render muted / struck-through; the disclosure is the **only**
  reveal path — with every control available outside edit mode (owner
  revision), edit mode has nothing to add to this panel.
- New `todos` table via a new embedded migration (`migrations/003_todos.sql`)
  and a new store file `internal/store/todos.go` following the existing
  plain-functions-over-`*pgxpool.Pool` pattern (Postgres — the project has no
  SQLite).
- CRUD mirroring the bookmarks pattern: server-rendered form POSTs wrapped in
  `http.CrossOriginProtection`, PRG redirects (303) with `?error=` for
  validation failures. **All todo controls are always visible (owner
  revision):** a compact quick-add row (title + due date + priority + Add) at
  the top of the panel, and per-row ✎ edit popover, 🗑 delete (with confirm)
  and ⠿ drag handle on every todo — no `#edit-toggle` gating in this panel
  (bookmarks, short links and groups keep their edit-mode-only controls), so
  creating, editing, deleting, completing and reordering todos works without
  JavaScript and without entering edit mode.
- Completion toggle: a small form POST (`POST /todos/{id}/done`) carrying the
  target done-state, so marking a todo done/undone needs no JavaScript.
- **Drag reordering** mirroring the bookmarks/shortlinks pattern (owner
  request): a `position` column, ⠿ drag handles (always visible in the todos
  panel after the owner revision), the vendored
  SortableJS, and a new `POST /api/todos/order` endpoint taking
  `{"ids":[…]}` that renumbers positions in one atomic transaction.
  Reordering requires JavaScript, exactly like the existing lists.
- **Export/import includes todos** (owner directive): `/api/export` gains a
  `todos` array alongside `shortlinks` and `groups`; `/api/import` validates
  and replaces todos with the same all-or-nothing, single-transaction semantics
  as the existing replacement — but **only when the JSON carries a `todos`
  key** (owner directive: a stale export without the key must not wipe
  todos; an empty array does clear them). The top-bar popover placeholder text
  and its confirm prompt are updated accordingly.
- **Placement (owner revision):** the bookmark area and the todos panel share
  a left-column wrapper (`.left-col`) that owns the `bookmarks` grid area, so
  the todos panel sits **directly under the bookmark card** — snug, with the
  grid's gap, whatever height the middle/right panels have. The first
  implementation's fifth grid row (`"todos . ."`) is retired; narrow screens
  keep the stacked flow, unchanged.

Explicit non-goals (flagged for owner review):

- Todos have **no URL field** — a todo is title + due date + priority + done.
- No "clear completed" bulk action — completed todos are hidden by default
  instead; deleting one is a single click.
- No first-run seeding of todos (the panel starts empty with an empty-state
  message; seeding examples makes sense for links, not for personal todos).
- The top-bar search box keeps searching bookmarks/short links only; todos are
  not indexed by it.
- Todos are not a live `/fragment/…` section and are not touched by the
  retention job.
- No configuration: thresholds, priorities and colours are fixed.

## Capabilities

### New Capabilities

- `todos`: the todo panel on the index page — data model, form CRUD, done
  toggle, urgency colour-coding, sort order, validation and empty state.

### Modified Capabilities

- `links-bookmarks`: the "Export and import" requirement changes — the export
  JSON shape gains a `todos` array and import replaces todos atomically with
  the rest of the data (including the validation rules and rejection
  behaviour for imported todos).
- `dashboard-server`: the "Index page" requirement enumerates the page's
  panels; the todos panel joins that enumeration.

## Impact

- `migrations/003_todos.sql` (new), `internal/store/todos.go` (new),
  `internal/store/links.go` (`ExportData`/`Export`/`Import` gain todos with
  key-presence semantics) plus a `ReorderTodos` following the existing
  `reorder` transaction.
- New `internal/todos` package (handlers + panel data), registered from
  `cmd/dashboard/main.go` next to `links.Register`; `internal/links` index
  page data (`pageData`) includes the todos for rendering.
- `web/templates/index.html` (todos section + partial include inside the
  left-column wrapper, export/import popover text) and a new
  `web/templates/todos.html` partial; `web/static/app.css`
  (panel, badges, urgency classes, completed-disclosure rules, the
  `.left-col` wrapper replacing the fifth grid row). All
  colours via existing `:root` variables only (`TestTheme` enforces this).
- `web/static/app.js`: a small addition mirroring the existing SortableJS
  wiring for the two todo lists (the zero-new-JS claim from the first draft is
  retired — drag reordering is JavaScript, like the existing lists); the file
  stays within its 250-line budget (currently 208).
- Tests beside the code, following the existing real-Postgres test pattern
  (`DATABASE_URL`, skipped without it): store CRUD/validation/order, handler
  CRUD/toggle/cross-origin/validation, export/import round trip and atomic
  rejection with todos.
- No new dependencies, no config changes, no CSP or security-header changes.
