# Proposal

## Why

Three everyday annoyances: every save, add or delete reloads the page with edit mode off, so
several changes in a row mean turning it on again each time; when a refresh fails a panel silently
keeps its old values, so a dead server can look like all green checks; and whether a status check
is set up correctly only shows after saving it.

## What Changes

- With JavaScript, edit mode stays on after a save, add or delete made in edit mode. An ordinary
  visit or reload still starts with it off.
- A live section whose refresh has been failing for a while loses its colours and says
  "last updated N min ago" until a refresh succeeds. A server that hangs counts as failing.
- The check add and edit forms get a **Test** button that runs the check once and shows state,
  latency and detail in the form, without storing anything. SNMP metrics are not tested.

Out of scope: refreshing while in edit mode, testing SNMP, keeping the scroll position after a
save, new dependencies.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `links-bookmarks`: edit mode survives the reload after a change.
- `dashboard-server`: live sections that cannot be refreshed say so.
- `status-checks`: a check can be tested before it is saved.

## Impact

- `web/static/app.js`, `web/static/app.css`, `web/templates/checks.html`, one attribute in
  `web/templates/index.html`.
- `internal/checks/web.go`: new route `POST /api/checks/test`. `internal/store/checks.go`: the
  existing defaults and validation become callable from there. No schema or config change.
- The new route makes the server connect to an address the client supplies (accepted, see
  design.md).
- `TestAppJSSizeBudget` rises to 380 lines. `README.md` and `NOTES.md` entries.
- Builds on `fix-form-input-loss` and `todo-done-undo-window`; implement after both.
