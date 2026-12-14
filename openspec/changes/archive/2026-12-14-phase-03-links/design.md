# Design: phase-03-links

## Context

Phases 1–2 left a server with `/healthz` (DB-gated), request logging, static
file serving and a pre-rendered placeholder index, backed by the §5 schema
(`shortlinks`, `bookmark_groups`, `bookmarks` exist but are unused). PLAN.md
§11 row 3 adds the short links and bookmarks feature (§6), the top bar (§7),
the theme-based layout (§8) and two cross-cutting pieces: security headers and
`http.CrossOriginProtection` (§6). Constraints from §0/§3: containers only via
`./build.sh`, no new Go dependencies (SortableJS 1.15.7 is vendored static
files), no timestamps in committed files, stdlib-first Go.

## Goals / Non-Goals

**Goals:** editable short links and bookmark groups (CRUD via plain forms),
reorder API (within and across groups, one transaction), export/import,
first-run seeding, icon fallback with a letter badge, search and edit mode in
a small `app.js`, security headers middleware, cross-site write protection,
and the §11 row-3 httptest checks.

**Non-Goals:** the other panels (phases 4–6), fragment refresh (phase 7), the
real about page (phase 8), smoke checks in `build.sh` (phase 9). The page keeps
the phase-2 placeholder look for everything below the bookmarks area.

## Decisions

- **Package split.** Store queries live in `internal/store` (phase-2 pattern:
  plain functions taking `*pgxpool.Pool`): `ValidateEntry`,
  `ListShortLinks`, `CreateShortLink`, `UpdateShortLink`, `DeleteShortLink`,
  the same trio for groups and bookmarks, `ReorderShortLinks`,
  `ReorderGroups`, `ReorderBookmarks` (optional `groupID` moves bookmarks
  between groups), `Export`, `Import`, `SeedIfEmpty`. Handlers live in
  `internal/links` and take `*pgxpool.Pool` directly — no store interface:
  the phase-3 tests run against the real database the compose test profile
  provides (the phase-2 throwaway-database pattern), so a fake would only
  add boilerplate with no second implementation. (This refines the earlier
  draft's `Store` interface idea; recorded here and in NOTES.md.)
- **URL/title validation** is one exported function in `internal/store`
  (`ValidateEntry(title, url string) error`): `url.Parse` must succeed, the
  scheme must be `http`/`https` (so `javascript:` and `data:` are rejected),
  the host must be non-empty, and the title must be 1–100 runes. Both the form
  handlers and `Import` call it, so the rule cannot drift between paths.
- **Routes.** HTML form routes (POST, then `http.Redirect` 303 to `/`):
  `POST /shortlinks`, `POST /shortlinks/{id}`, `POST /shortlinks/{id}/delete`,
  and the same pattern for `/groups` and `/bookmarks` (bookmarks carry
  `group_id`). JSON API routes: `POST /api/{shortlinks|groups|bookmarks}/order`
  (`{"ids":[…]}`, bookmarks also `group_id`), `GET /api/export`,
  `POST /api/import`. `GET /` moves from `internal/web` to `internal/links`
  because it now needs database data; `internal/web.NewMux` keeps `/healthz`
  and `/static/` and gains the security-headers middleware.
- **CrossOriginProtection.** One `http.CrossOriginProtection` value wraps
  every data-changing route (`mux.Handle(method, path, cop.Handler(h))`).
  Go 1.25+ stdlib: it allows safe methods and same-origin requests (matching
  `Origin`/`Sec-Fetch-Site` against the `Host`) and answers 403 otherwise.
  Comment in code explains it for Python readers.
- **Security headers** are `web.SecurityHeaders(h)` middleware setting the §6
  CSP, `X-Content-Type-Options` and `Referrer-Policy`, applied to the whole
  mux in `NewMux` so every response (page, static, API, health) carries them.
  SortableJS is served from `/static/vendor/` (same origin), so
  `script-src 'self'` still allows it.
- **Templates.** The index is now rendered per request with `html/template`
  from the embedded FS (the phase-2 pre-render is removed). One template file
  `web/templates/index.html` with `{{range}}` over short links and groups.
  All escaping is automatic; no `fmt.Sprintf` HTML. A template func
  `faviconURL` computes `<scheme>://<host>/favicon.ico` for empty `icon_url`.
- **Edit mode without JS dependency.** The toggle is a hidden checkbox +
  pencil label in the top bar; CSS `:has(#edit-toggle:checked)` reveals the
  add/edit/delete controls and drag handles. Forms therefore work with
  JavaScript fully disabled. `app.js` additionally toggles a `body.editing`
  class (for Sortable init) and stays the home of search, the icon-error
  listener and the confirm dialogs — under ~150 lines.
- **Delete confirmation.** Chosen: an `onsubmit`-style confirm attached in
  `app.js` to every `form[data-confirm]` (`window.confirm`), rather than an
  inline `onsubmit` attribute — inline handlers are blocked by the CSP
  (`script-src 'self'`), and one listener covers all delete forms. Without
  JS, delete forms still submit (unconfirmed).
- **Icon failure badge.** `app.js` adds a capture-phase `error` listener on
  `document`; when an `<img>` inside a link chip or bookmark fails, it is
  replaced by a `<span class="badge">` with the title's first letter, coloured
  by a CSS class chosen from `title.codePointAt(0) % 8` (eight badge classes
  using theme colours, so no colour literals outside `:root`). Inline `onerror`
  would be blocked by the CSP, hence the listener.
- **Reorder transactions.** Each `Reorder*` runs in one transaction: validate
  that the id set matches the table (bookmarks: all ids exist; when `groupID`
  is set they move to it), then `UPDATE … SET position = $n` per id in list
  order. A mismatch rolls back, so a bad request changes nothing.
- **Export/import shapes.** Export: `{"shortlinks":[{"title","url","icon_url"}],
  "groups":[{"name":…,"bookmarks":[{"title","url","description","icon_url"}]}]}`
  — no ids or positions (they are assigned on import). Import validates every
  entry first, then in one transaction deletes all rows and reinserts in list
  order with `position` = index. The UI is a form (file picker + confirm via
  `app.js`); the handler reads the JSON body.
- **First-run seeding.** `store.SeedIfEmpty` counts the three tables; when all
  are empty it inserts the examples in one transaction. Called from
  `cmd/dashboard` after `Migrate`. Chosen example data (recorded per task):
  short links ArgoCD `https://argo.example.com`, Notes
  `https://notes.example.com`, Chat `https://chat.example.com`; one group
  "Examples" with bookmarks Go `https://go.dev`, PostgreSQL
  `https://www.postgresql.org`, MDN `https://developer.mozilla.org`.
  `example.com`-style URLs because the real LAN hostnames are unknown and the
  seed rows are meant to be replaced.
- **Search.** "/" focuses the search box (when not already typing in a field);
  typing filters items whose `data-search` text (title + url, lowercased)
  contains the query; Enter opens the first visible match, else
  `https://www.google.com/search?q=<query>` (Google chosen as the default web
  search — recorded per task; it is a plain URL template in `app.js`).
- **About placeholder.** The top bar's ⓘ is a disabled link
  (`<a class="disabled" aria-disabled="true">`, no href) with a tooltip "About
  — arrives in phase 8". Chosen over a hidden icon so the §7 top-bar layout is
  complete now; the real page replaces it in phase 8.
- **SortableJS vendoring.** Download `Sortable.min.js` 1.15.7 and its LICENSE
  from the official jsDelivr/GitHub release into
  `web/static/vendor/sortable/`; verify the version banner inside the file
  (`// Sortable 1.15.7`) and record the exact URLs in NOTES.md. Not a Go
  module, so `go.mod` is untouched and `tidy` is not needed.
- **`app.js` line budget.** Search filter + "/" focus, edit-mode class toggle,
  capture-phase image-error badge, Sortable init/teardown per list, order
  POSTs after drops, delete/import confirms. Target < 150 lines; a test reads
  the embedded file and fails above 150 lines so the budget stays honest.

## Risks / Trade-offs

- `http.CrossOriginProtection` behaviour on requests without an `Origin`
  header (curl, tests) → verified empirically in the phase tests; same-origin
  and header-less requests must pass, cross-origin must 403.
- SortableJS multi-list drag (bookmark between groups) needs careful
  `onAdd`/`onUpdate` handling to avoid double POSTs → guard with a flag and
  re-POST the full target-list order after every drop.
- Re-rendering the index on validation errors loses form input → acceptable
  for this phase; the error message names the offending field.
- The index route moving from `internal/web` to `internal/links` changes the
  phase-2 `TestIndex` → moved/rewritten in the links tests against the real
  DB (the compose test profile provides it).

## Migration Plan

Schema already exists (phase 2); no new migration. Seeding only touches empty
tables, so re-running is harmless. Rollback is `git revert` of the phase
commit (orchestrator's job).

## Open Questions

- (none)