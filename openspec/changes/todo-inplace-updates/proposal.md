# Proposal

## Why

Marking a todo done, undoing, adding, editing or deleting one loads the whole page again. That is
slow to look at and resets the scroll position, the search text and an opened "Show completed" list.

## What Changes

- With JavaScript, these five actions update only the todo panel. Everything else on the page stays
  as it is, including edit mode, unsaved input in the panel and "Show completed".
- A failed done toggle, undo or delete shows its message in the todo's row. Failed adds and edits
  keep their message in the form.
- After adding a todo, the title field is empty and focused, ready for the next one.
- Unchanged: the 60-second undo, the server, the page without JavaScript (it reloads), and the
  reload after saving short links, bookmarks, groups and checks.

Out of scope: syncing the panel between tabs, and the reload after a failed reorder.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `todos`: adds updates in place; the done toggle, the undo window and the rejected todo forms no
  longer refer to a reload or exclude the done toggle and delete.
- `links-bookmarks`: the scenario "change outside edit mode" used adding a todo as its example of a
  page load.

## Impact

- `web/static/app.js`, two small rules in `web/static/app.css`. No template, handler, route, schema
  or dependency change.
- `internal/links/links_test.go`: which forms the script submits, markup the script relies on, and
  the `app.js` line limit (380 to at most 450).
- `NOTES.md` entry.
