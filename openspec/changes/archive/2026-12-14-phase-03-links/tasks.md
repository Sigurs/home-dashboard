# Tasks: phase-03-links

## 1. Vendored SortableJS

- [x] 1.1 Download SortableJS 1.15.7 (`Sortable.min.js` + `LICENSE`) from the official release into `web/static/vendor/sortable/`; verify the version banner inside the file and record the source URLs in NOTES.md. No Go module, `go.mod` untouched.

## 2. Store queries (internal/store)

- [x] 2.1 `ValidateEntry(title, url)`: `url.Parse` must succeed, scheme http/https only (reject `javascript:`, `data:`, …), non-empty host, title 1–100 runes; clear error naming the problem.
- [x] 2.2 Link queries: `ListShortLinks`, `CreateShortLink`, `UpdateShortLink`, `DeleteShortLink`; `ListGroups`, `CreateGroup`, `UpdateGroup`, `DeleteGroup`; `ListBookmarks`, `CreateBookmark`, `UpdateBookmark`, `DeleteBookmark` (ordered by position).
- [x] 2.3 `ReorderShortLinks(ids)`, `ReorderGroups(ids)`, `ReorderBookmarks(ids, groupID)`: one transaction each; unknown id ⇒ rollback, nothing changes; `groupID` moves bookmarks between groups; positions rewritten from the id order.
- [x] 2.4 `Export` → `{shortlinks, groups:[{name, bookmarks}]}` JSON shape; `Import` validates every entry, then replaces everything in one transaction.
- [x] 2.5 `SeedIfEmpty`: when shortlinks, groups and bookmarks are all empty, insert the example short links (ArgoCD, Notes, Chat) and one example group ("Examples") with a few example bookmarks in one transaction; non-empty tables are left alone.

## 3. Handlers (internal/links)

- [x] 3.1 Handler wiring (store functions take `*pgxpool.Pool` directly, no interface — see design.md): form routes (POST → 303 redirect to `/`) for create/update/delete of short links, groups and bookmarks; every data-changing route wrapped in `http.CrossOriginProtection`.
- [x] 3.2 JSON API: `POST /api/{shortlinks|groups|bookmarks}/order` (`{"ids":[…]}`, bookmarks also `group_id`), `GET /api/export`, `POST /api/import` (confirms replace-all; invalid entry ⇒ 4xx and no changes). Validation rejects `javascript:` URLs on both form POST and API paths.
- [x] 3.3 `GET /` moved from `internal/web` to `internal/links`: per-request `html/template` render of short links + groups + bookmarks from the embedded FS, with the `faviconURL` template func (empty `icon_url` → `<origin>/favicon.ico`); page renders without JavaScript (forms only).

## 4. Page: template, CSS, app.js

- [x] 4.1 `web/templates/index.html`: top bar per §7 (short links, [+] add, search, ✎ edit toggle, ⓘ about placeholder), bookmark groups as grid columns, edit controls (add/edit/delete forms, drag handles) revealed by the edit-mode checkbox via CSS `:has()` so forms work without JS.
- [x] 4.2 `web/static/app.css`: grid layout per §7/§8 (collapses to one column under 800 px), top bar, chips, badges, edit-mode visibility; only `var(--…)` colours.
- [x] 4.3 `web/static/app.js` (< ~150 lines, tested): "/" focuses search, typing filters bookmarks and short links, Enter opens first match or `https://www.google.com/search?q=…`; edit-mode class toggle; capture-phase `error` listener replacing failed icons with a coloured first-letter badge; SortableJS init + order POSTs (including cross-group bookmark moves); `form[data-confirm]` confirm dialogs (delete, import).
- [x] 4.4 `internal/web`: `SecurityHeaders` middleware (CSP `default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`) applied to the whole mux; `NewMux` keeps `/healthz` + `/static/`; remove the pre-rendered index.
- [x] 4.5 `cmd/dashboard/main.go`: call `SeedIfEmpty` after `Migrate`; wire the links handlers into the mux.

## 5. Acceptance criteria (PLAN.md §11 phase 3 check)

- [x] 5.1 httptest tests (real DB via the compose test profile, skip without `DATABASE_URL`): CRUD for short links, groups and bookmarks (create, update, delete).
- [x] 5.2 Reorder within a group AND across groups: positions rewritten correctly, one transaction (unknown id ⇒ nothing changes).
- [x] 5.3 `javascript:` URL rejected on both the form POST and the API path.
- [x] 5.4 Cross-origin POST → 403; same-origin POST → works.
- [x] 5.5 Export → import round trip: export, replace via import, data identical.
- [x] 5.6 Seeding: empty tables get the examples; non-empty tables are left alone.
- [x] 5.7 `./build.sh lint` passes.
- [x] 5.8 `./build.sh test` passes.
- [x] 5.9 `./build.sh image` passes (image still under 30 MB).
- [x] 5.10 `./build.sh up`, `curl localhost:8080/` returns 200 and contains a seeded title, then `./build.sh down`.
- [x] 5.11 `NOTES.md` updated: SortableJS source + verification, example seed URLs, search template choice, about-placeholder choice, delete-confirm pattern, any deviations.