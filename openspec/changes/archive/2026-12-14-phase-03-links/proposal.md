# Proposal

## Why

Phase 3 of PLAN.md §11 row 3: "Short links, bookmarks, edit mode, reorder,
export/import, search, first-run seeding". The server currently serves a static
placeholder index over a real database (§5 schema, phase 2). The first real
panels — the short-link top bar and the bookmark groups — turn the dashboard
into something useful, and the phase also lands two cross-cutting pieces the
later panels depend on: the security-headers middleware (§6) and the
cross-site-write protection pattern (§6).

## What Changes

- New `internal/links`: handlers and logic for short links and bookmark
  groups/bookmarks. Editing is plain HTML forms (POST, then redirect); delete
  asks for confirmation via a delegated `form[data-confirm]` listener in
  `app.js` (inline handlers are blocked by the CSP).
- Validation (§6): URLs must be `http`/`https` (anything else — `javascript:`,
  `data:`, … — is rejected with a clear error, in both form POSTs and the JSON
  API); titles are 1–100 characters.
- Store queries in `internal/store` (phase-2 pattern): list/create/update/
  delete for short links, groups and bookmarks; `Reorder*` functions that
  rewrite `position` in one transaction (bookmarks can move between groups via
  `group_id`); `Export`/`Import` (import replaces everything in one
  transaction); `SeedIfEmpty` for first-run seeding.
- First-run seeding (§6): when the link tables are empty, seed example short
  links (ArgoCD, Notes, Chat) and one example group with a few example
  bookmarks, so the page is never blank.
- API: `POST /api/{shortlinks|groups|bookmarks}/order` takes `{"ids":[…]}`
  (bookmarks also `group_id`); `GET /api/export` returns
  `{shortlinks, groups:[{name, bookmarks:[…]}]}`; `POST /api/import` replaces
  everything, UI confirms first.
- Icons (§6): empty `icon_url` renders `<origin>/favicon.ico` of the link;
  load failure shows a coloured first-letter badge, swapped in by a
  capture-phase `error` listener in `app.js` (inline `onerror` is blocked by
  the CSP).
- Top bar per §7: short links, `[+]` add, search box, ✎ edit toggle, ⓘ about
  placeholder (the real about page is phase 8). Edit mode reveals add/edit/
  delete controls and drag handles.
- Search: "/" focuses the box; typing filters bookmarks and short links;
  Enter opens the first match or else a web search
  (`https://www.google.com/search?q=`).
- Drag-and-drop reordering uses SortableJS 1.15.7 vendored into
  `web/static/vendor/sortable/` (§3 — static files, not a Go module).
- The index page becomes dynamic: `html/template` from the embedded templates,
  CSS grid layout per §7/§8, and it keeps working without JavaScript (forms
  still submit; only drag-and-drop needs JS).
- Security headers middleware (§6 cross-cutting): `Content-Security-Policy`
  (`default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'`),
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`.
- Every route that changes data is wrapped in `http.CrossOriginProtection`
  (Go 1.25+ stdlib); cross-origin POST → 403.
- No new Go dependencies (§3): pgx and yaml/v4 only; SortableJS is vendored
  static files.

## Capabilities

### New Capabilities

- `links-bookmarks`: the short links and bookmarks feature — validation,
  CRUD through forms, reordering, icons with fallback badge, export/import,
  first-run seeding, cross-site protection, top bar, search and edit mode.

### Modified Capabilities

- `dashboard-server`: the index page changes from a static placeholder to a
  dynamically rendered page (short links, bookmark groups, search, edit
  controls) that works without JavaScript; the server gains the §6 security
  response headers on every response.

## Impact

- New files: `internal/links/` (handlers, templates, tests),
  `web/static/app.js`, `web/static/vendor/sortable/` (SortableJS 1.15.7 +
  LICENSE).
- Changed files: `internal/store/` (link queries), `internal/web/` (index
  becomes dynamic, security-headers middleware, mux wiring),
  `web/templates/index.html`, `web/static/app.css`, `cmd/dashboard/main.go`
  (seed on startup, wire links handlers), `NOTES.md`.
- No dependency changes; no behavior removed (`/healthz`, logging and
  `/static/` stay as they are).