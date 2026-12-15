# Design

## Context

See proposal.md — Why. Constraints that shape the approach, all observed in
the current code:

- **Storage is Postgres, not SQLite.** `internal/store/store.go` uses
  `*pgxpool.Pool`; migrations are embedded `migrations/NNN_name.sql` files
  applied by `store.Migrate` (latest is `002_device_address.sql`), so the new
  table ships as `migrations/003_todos.sql`.
- **Store pattern**: plain functions over the pool, no repository struct
  (`internal/store/links.go`); validation errors wrap
  `store.ErrInvalidEntry` so handlers map them to 4xx/`?error=` instead of
  500 (`formRedirect` in `internal/links/links.go`).
- **Handler pattern**: `internal/links.Register` registers index/fragments and
  every form POST wrapped in `http.CrossOriginProtection`, answering with PRG
  303 redirects (`formRedirect`, `pathID`). The index handler builds `pageData`
  in `pageData()` and executes `indexTmpl` (`templates/*.html`, parsed once via
  `ParseFS`); each live section is also a named partial rendered standalone at
  `/fragment/{name}` for a fixed whitelist (`fragmentNames`).
- **Edit mode without JS**: `#edit-toggle` checkbox + `body:has(#edit-toggle:checked)
  .edit-only` rules in `web/static/app.css`; `web/static/app.js` is progressive
  enhancement only, capped at 250 lines by a test in `internal/links/links_test.go`
  (currently 208). CSP (`internal/web/server.go`) blocks inline scripts and
  handlers, so any new JS goes into app.js itself.
- **Ordering pattern today** (the one to mirror): bookmarks/shortlinks/groups
  carry a `position int NOT NULL` column; `store.reorder` (in
  `internal/store/links.go`) renumbers positions from a `{"ids":[…]}` request
  in one transaction and rolls back on an unknown id; the endpoints are
  `POST /api/{shortlinks,groups,bookmarks}/order` wrapped in
  `CrossOriginProtection`; `initSortables` in app.js builds one SortableJS per
  list (`handle: ".drag-handle"`, `postOrder`/`idsIn` helpers, page reload on
  failure); templates render a `⠿` `drag-handle edit-only` span per row.
- **Grid layout**: `web/static/app.css` `@media (min-width: 801px)` defines
  `grid-template-areas` (tiles row, bookmarks spanning the left column rows
  2–4, six panels in two right columns), content-sized rows, `align-content:
  start` — leftover space sits at the bottom of the columns as background.
- **Theme rule**: all colours are `:root` custom properties;
  `TestTheme` in `internal/web/server_test.go` fails on any colour literal
  outside `:root`. The palette already has `--green`, `--yellow`, `--red`,
  `--orange`, `--blue`, `--magenta`, `--fg-dim`, `--comment`.
- **Export/import today**: `store.ExportData{ShortLinks, Groups}` (no version
  field), `store.Export`/`store.Import` validate everything first, then in one
  transaction delete `bookmarks`, `bookmark_groups`, `shortlinks` and insert.
  Tests: `TestExportImportRoundTrip`, `TestImportFormRedirects`,
  `TestCrossOriginPOSTForbidden` (path list), invalid-entry tests, and
  `resetTables` (truncates the tables between tests) in
  `internal/links/links_test.go`.
- Tests run against a real Postgres via `DATABASE_URL` (compose test profile,
  `./build.sh test`) and skip without it — every package's `TestMain` follows
  this pattern.

## Goals / Non-Goals

**Goals:**

- One new package `internal/todos` for handlers + panel data, mirroring how
  `internal/checks`/`internal/electricity` own a panel and `internal/links`
  owns form CRUD, without growing `internal/links` beyond links/bookmarks.
- Reuse existing mechanisms everywhere: migration runner, `ErrInvalidEntry`,
  `CrossOriginProtection`, PRG redirect, `:has()` edit mode, `:root` colours,
  the existing SortableJS wiring and `postOrder`/`idsIn` helpers.
- Minimal new JavaScript: a few app.js lines registering Sortable on the two
  todo lists (drag reordering is JavaScript, exactly like the existing
  lists); the file stays within its 250-line budget. Zero new dependencies.

**Non-Goals (design level):**

- No fragment/live refresh for todos (see Decision 5); no retention rule; no
  seeding; no config; no search integration; no "clear completed" bulk
  action.

## Decisions

### 1. Schema: `migrations/003_todos.sql`

```sql
CREATE TABLE todos (
	id bigserial PRIMARY KEY,
	title text NOT NULL,
	due_date date,
	priority text NOT NULL DEFAULT 'medium'
		CHECK (priority IN ('high', 'medium', 'low')),
	done bool NOT NULL DEFAULT false,
	position int NOT NULL
);
```

- `due_date` is nullable (owner asked for due dates; a todo without one is
  legitimate and renders neutral — recorded assumption). `date`, not
  `timestamptz`: urgency is day-granular and the "no times of day" rule
  favours plain dates.
- Priority constrained in the database *and* validated in the store, so a
  bad row cannot be inserted by any path (form or import).
- `position` carries the manual order (owner request: drag reordering), the
  same column the links tables use; new todos append at the end
  (`MAX(position)+1`, mirroring `CreateShortLink`).

### 2. Store: `internal/store/todos.go`

Mirror `links.go` exactly: a `Todo` struct (`ID`, `Title`, `DueDate
*time.Time`, `Priority`, `Done`, `Position`), `ListTodos`, `CreateTodo`
(appends at `MAX(position)+1`), `UpdateTodo`, `DeleteTodo`,
`ReorderTodos` (delegates to the existing unexported `reorder(ctx, pool,
"todos", ids, 0)` transaction — position = index, all ids must exist or
rollback), plus one validation helper (`validateTodo(title, priority,
dueDate)`) wrapping `ErrInvalidEntry` — title 1–100 runes trimmed (same rule
as `ValidateEntry`), priority in the enum, due date parsed as `2006-01-02`
when non-empty. `ListTodos` returns manual order (`ORDER BY position, id`);
the template splits the result into the not-done and done lists, each
rendered in that order (Decision 4).

Export/import changes live in `internal/store/links.go` next to the existing
export code: `ExportData` gains `Todos *[]ExportTodo \`json:"todos"\`` — a
**pointer**, so an absent (or null) `todos` key unmarshals to nil and import
can tell "key missing" from "empty array"; `ExportTodo{Title, DueDate string
\`json:"due_date,omitempty"\`, Priority string, Done bool}` (date as
`YYYY-MM-DD` string, empty = no due date, so the JSON stays round-trip
stable). `Export` always populates `Todos` (empty slice → `"todos":[]`, never
omitted). `Import` validates todos in the same first pass; it deletes and
reinserts `todos` in the same transaction **only when `Todos != nil`**
(owner directive — Decision 8). The export format carries no version field
today and gains none — the `todos` key is additive, and Go's
`json.Unmarshal` leaves the pointer nil when the key is absent.

### 3. Handlers: new `internal/todos` package

`Register(mux *http.ServeMux, pool *pgxpool.Pool)` mirroring
`links.Register`'s wiring (each mutating route wrapped in its own
`http.CrossOriginProtection`), called from `cmd/dashboard/main.go` right
after `links.Register`. Routes:

- `POST /todos` — create (form fields `title`, `due_date`, `priority`)
- `POST /todos/{id}` — update
- `POST /todos/{id}/delete`
- `POST /todos/{id}/done` — set done state
- `POST /api/todos/order` — reorder; JSON body `{"ids":[…]}`, answered
  `{"ok":true}` or 400/500 like the existing order endpoints (the handler
  decodes the body itself and calls `store.ReorderTodos`; the links
  `orderRequest` type stays in `internal/links` untouched)

The done toggle carries an explicit target state in a hidden form field
(`done=true|false`, value = the opposite of the current state), so the server
writes it directly — no read-modify-write race, works without JS. Alternative
considered: server-side blind toggle (flip the flag) — rejected because two
rapid clicks could double-apply; and a visible checkbox + submit — rejected
because a bare checkbox cannot submit without JS, so a button is needed
anyway. The button label reflects the target action ("✓" / "↺").

`PanelData(ctx, pool)` returns the todos in manual order split into the
not-done list and the done list, each with a per-todo precomputed urgency
class (`red` due ≤ today, `yellow` due ≤ today+3d, `green` beyond, empty
when no due date or done) computed against the server's current date —
computed server-side so the colour coding is testable and identical in every
render path.

`internal/links.pageData` gains `Todos []todos.TodoView` (or the panel type)
populated from `todos.PanelData`; `internal/todos` does not import
`internal/links`, so there is no import cycle (todos → store/web only).

### 4. Manual ordering mirrors the links pattern (owner request)

The first draft's fixed sort (done → priority → due date) is **replaced** by
manual position order, exactly mirroring bookmarks/shortlinks: a `position`
column, `⠿` drag handles, SortableJS per list, and
`POST /api/todos/order` renumbering positions in one atomic transaction
(Decision 1–3). No second ordering scheme is invented: priority stays a
badge attribute and urgency colours are unaffected by order. (Owner
revision: the handles are **always visible** in the todos panel — the
edit-mode gating the links lists use does not apply here, Decision 5.)

The panel renders **two lists** — active (`done = false`) and completed
(`done = true`), each `ORDER BY position, id` — because completed todos are
hidden behind a disclosure (Decision 5). One position column serves both
lists safely: positions are only ever compared *within* a list, and each
list's order endpoint renumbers only the ids it is given, so overlapping
position values across the two lists are harmless. SortableJS is registered
on both lists **without** a shared group (unlike bookmarks moving between
columns): a todo changes list only via the done toggle, never by dragging.
New todos append at the end; marking done/undone keeps the todo's position,
so it lands where its old position falls within the other list.

### 5. Template: `web/templates/todos.html` partial, no fragment

A new partial defining `{{define "todos"}}` (the existing `ParseFS` of
`templates/*.html` picks it up automatically) included from `index.html`
right after the `.bookmarks-area` section as
`<section class="panel todos" aria-label="Todos">{{template "todos" .}}</section>`.

Deliberately **not** added to `fragmentNames` and given **no**
`data-refresh`: fragments exist for machine-generated live sections (§7);
todos are user content, and a timed fragment swap would fight the user's
edits (a half-filled popover form would vanish). Every change already ends
in a full PRG reload. Alternative considered: a slow refresh (60 s) —
rejected for the same edit-clobbering reason; can be added later without
spec changes if the owner asks.

Markup mirrors the bookmark rows: each row carries a `⠿` `drag-handle`
span, a done-toggle form with the ✓/↺ button, a priority badge, and a
due-date span with the urgency class (`class="due due-red"` etc. — colours
via existing `:root` vars), plus the ✎ `<details>` edit popover (title, date
input `type="date"`, priority `<select>`, prefilled) and the 🗑 delete form
with `data-confirm` (the existing delegated confirm listener in app.js
covers it). Two `<ul>`s — `.todos-list` (not done) and `.todos-completed`
(done) — each `<li data-id>` like the bookmark rows, so the existing `idsIn`
helper works unchanged. Empty state: a muted "No todos yet." line.

**Owner revision (feedback on the first implementation):** *"todo should be
addable outside the edit mode for easy add/edit/reorder"*. None of the above
carries `edit-only` — every control works with the global ✎ toggle off
(bookmarks, short links and groups keep their edit-mode gating). The
first draft's `+` add-new `<details>` `<li>` is replaced by a **compact
quick-add row** (`.todo-add`: title input `flex: 1`, date input, priority
`<select>`, Add button — one slim flex row, like `.add-group`) directly
under the panel heading, posting the existing `POST /todos` form.

**Completed visibility** uses the project's own checkbox + `:has()` idiom
rather than the `<details>` first sketch: a visually-hidden
`#show-completed` checkbox with a "Show completed (n)" label, plus CSS

```css
.todos-completed { display: none; }
body:has(#show-completed:checked) .todos-completed { display: flex; }
```

Rationale for the deviation (recorded): a closed `<details>` cannot be
forced open by CSS; the checkbox pattern reuses the exact mechanism the
`#edit-toggle` already proves and needs no JS.

**Decision (owner revision, recorded):** the first draft also revealed the
completed list in edit mode (`body:has(#edit-toggle:checked)
.todos-completed`), because completed todos then had no other way to stay
editable. That rule is **removed**: with the per-item controls always
visible, edit mode adds nothing to this panel, the disclosure is the single
reveal path, and the special case would only surprise. The state is **not**
persisted across reloads — every page load starts with completed hidden
(recorded assumption; persisting would need a cookie/localStorage or a
server-side flag, neither justified for a per-page disclosure). The
disclosure label is only meaningful when completed todos exist; with none,
it does not render.

**app.js addition** (the retired zero-JS claim): extend `initSortables` with
one loop registering Sortable on `ul.todos-list` and `ul.todos-completed`
(`handle: ".drag-handle"`, `animation: 150`, `onEnd` → `postOrder(
"/api/todos/order", { ids: idsIn(list) })`) — roughly five lines reusing the
existing helpers, keeping the file within its 250-line budget (208 today).
The existing failure behaviour applies: a failed order POST reloads the page
to server truth.

### 6. Grid placement: left-column wrapper (revised — owner feedback)

The first implementation gave the grid a fifth row (`"todos . ."`) below the
bookmarks column. That left a **visible gap** whenever the middle/right
panels are taller than the bookmark card: row 5 starts below row 4, not
below the bookmark card (owner: *"the todo should be directly under the
links thing"*).

The revised layout wraps `.bookmarks-area` and the `.todos` section in one
container that owns the `bookmarks` grid area; the two children stack inside
it with the grid's gap, so the todos panel is always snug under the bookmark
card:

```html
<div class="left-col">
    <section class="bookmarks-area">…</section>
    <section class="panel todos">…</section>
</div>
```

```css
/* narrow screens: the wrapper is layout-neutral */
.left-col { display: contents; }

@media (min-width: 801px) {
    .left-col {
        grid-area: bookmarks;
        align-self: start;
        min-width: 0;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: 0.75rem; /* the grid's gap */
    }
}
```

The fifth grid row and `.todos { grid-area: todos; }` are retired; the
`grid-template-areas` go back to four rows. `display: contents` below 801 px
keeps the stacked flow **byte-identical** to the pre-wrapper DOM (the
wrapper contributes no box). Two selector adaptations follow from the DOM
change — `main > X` matches the element tree, not the box tree, so
`display: contents` does not help here:

- `body.dashboard-page main > section.panel` (the dashboard density/padding
  override) no longer matches `.todos`; it gains
  `body.dashboard-page main > .left-col > section.panel` (the only panel
  inside the wrapper — the group panels stay excluded, as before).
- The margin-neutralising list loses `main > .bookmarks-area` and
  `main > .todos` (neither has a base-flow margin to neutralise; they can
  no longer match anyway).

Alternative considered: keeping five rows and stretching `.bookmarks-area`
over them — rejected, it cannot express "snug under the card" (the row
track heights are shared with the right column). `display: contents` on the
wrapper as the *whole* fix — rejected: it leaves the two panels as separate
grid items in separate rows, the gap remains.

### 7. Priority badge colours avoid red/yellow/green

Urgency owns red/yellow/green; reusing them for priority would make a red
badge ambiguous ("high priority" vs "overdue"). Decision: small text badges
using existing palette vars — high `--orange`, medium `--blue`, low
`--fg-dim` (muted). Raised for owner review in the first draft; the review
drew no objection, so the choice stands.

### 8. Export/import integration (owner directives: todos included; stale export must not wipe todos)

No new endpoints — the existing `/api/export`/`/api/import` gain the `todos`
key (Decision 2). Validation and rejection semantics are unchanged: validate
everything first (invalid todo → whole import rejected, nothing written, 400
for API calls / `?error=` for the form), then replace in one transaction.

The one deliberate asymmetry, **chosen explicitly by the owner over uniform
replace-everything semantics**: links, groups and bookmarks are always
replaced, but todos are replaced **only when the import JSON carries a
`todos` key** — present (even `[]`) replaces (empty array clears); absent or
null leaves stored todos untouched, so an export saved before this change
imports without data loss. Implementation: `ExportData.Todos` is a pointer
slice (nil = key absent); `Export` always emits the key (`"todos":[]` when
empty, keeping round trips byte-stable). The first draft's
"missing key = wipe" consequence is withdrawn.

Confirmation text: the top-bar popover's `data-confirm` currently reads
"Replace ALL short links and bookmarks with the imported JSON?" — it is
updated to "Replace short links, bookmarks — and todos when the JSON
contains them — with the imported JSON?" so the prompt stays truthful about
both the todos replacement and its conditionality. The textarea placeholder
JSON shape gains `"todos":[…]`.

## Risks / Trade-offs

- [Stale export could wipe todos] → Resolved by owner decision (Decision 8):
  a missing `todos` key leaves stored todos untouched; only an explicit
  `todos` array replaces them.
- [Position values overlap between the active and completed lists] →
  Harmless by construction (Decision 4): each list only compares positions
  within itself, and each reorder call renumbers only the ids it sends.
- [Completed visibility resets on every reload] → Accepted (Decision 5):
  the disclosure is per-page-load by design; persisting it would add state
  for little gain.
- [Fifth grid row adds a row even when todos are empty] → Retired with the
  wrapper approach (Decision 6): the panel sits in the left column, so an
  empty todos panel is one short line under the bookmark card — no separate
  row, and the add control stays reachable (the panel always renders).
- [No JS-free due-date picker niceties] → `<input type="date">` degrades to a
  text field in old browsers; the store still validates the format, so worst
  case is a typed `YYYY-MM-DD` and a clear validation error. Fine.
- [`internal/links` test helpers (resetTables, postForm) live in the links
  package] → The todos handler tests get their own small copies in
  `internal/todos` rather than a shared testing package — mirrors how
  `internal/checks` already duplicates the throwaway-database setup.
- [Drag reordering needs JavaScript] → Same trade-off the existing lists
  already made (links-bookmarks spec: "drag-and-drop require JavaScript");
  CRUD, the done toggle and the completed disclosure all stay JS-free.

## Migration Plan

Single additive migration (`003_todos.sql`); deploy = normal image build,
`store.Migrate` applies it at startup. Rollback: revert the binary; the extra
table is inert for the old version (old code never references it, and old
import/export simply ignore the `todos` key — but note a rollback after
todos were created loses access to them until re-upgrade; acceptable for a
LAN single-user tool).
