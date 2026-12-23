# Proposal

## Why

When an add or edit form is rejected (for example an http status check with the target
`172.20.1.1:80`), the page reloads, the form closes and everything typed is lost. Separately,
pressing + in the top bar makes a second + appear, which must be pressed too before a form shows.
The first + does nothing but turn on edit mode, which the pencil button already does.

## What Changes

- With JavaScript, a rejected add or edit form stays open with every field as typed and shows the
  server's error message inside the form. This covers short links, bookmark groups, bookmarks,
  status checks and todos. A failed connection or an unexpected response is reported the same way.
- The + that turns on edit mode is removed from the top bar. The pencil button turns on edit mode,
  and the top bar then shows one +, which opens the add-short-link form.
- Without JavaScript, forms still redirect back with the error on the page.

Out of scope: accepting http targets without a scheme, the import form, the todo done toggle,
delete forms, other UI changes, new dependencies.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `links-bookmarks`: rejected link, bookmark and group forms keep their input; the top bar shows
  its add control only in edit mode.
- `status-checks`: rejected check forms keep their input.
- `todos`: rejected todo forms keep their input.

## Impact

- `web/static/app.js`, `web/static/app.css`, and one label removed from `web/templates/index.html`.
- Tests in `internal/links`, `internal/checks` and `internal/todos`. The `app.js` size budget test
  rises from 250 to 300 lines.
- `NOTES.md` entry, and the top bar sketch in `PLAN.md`. No change to handlers, validation, messages, database or dependencies.
