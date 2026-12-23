# Proposal

## Why

Marking a todo done makes its row vanish from the list at once, into the
hidden "Show completed" section. A misclick is therefore hard to notice and
takes several steps to revert.

## What Changes

- A todo marked done stays in the active list for about a minute, struck
  through, with its undo button visible. One click reverts it.
- After that the row fades out and moves to the completed section. It waits
  while the user is hovering, focusing, editing or dragging.
- The undo window survives page reloads in the same browser tab.
- Done is still stored immediately; other tabs and devices see the todo as
  completed at once.
- Without JavaScript nothing changes.
- The "Show completed (n)" count includes rows still in their undo window.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `todos`: adds the undo window, and makes it an exception to "Completed
  todos are hidden by default".

## Impact

- `web/static/app.js`, `web/static/app.css`, and one `data-position`
  attribute on both row variants in `web/templates/todos.html`.
- Tests: one assertion on the index page (`internal/links/links_test.go`) and
  a higher `app.js` line budget. A `NOTES.md` entry.
- No handler, schema, export format or dependency change.
