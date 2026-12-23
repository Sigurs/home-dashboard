# Tasks

## 1. Template

- [x] 1.1 Add `data-position="{{.Position}}"` to the active and completed rows in `web/templates/todos.html`. Extend `TestIndexRendersTodosPanel` in `internal/links/links_test.go` to check it on one row of each kind; verify the test fails before the template change and passes after (`./build.sh test`).

## 2. Undo window

- [x] 2.1 In `web/static/app.css`, add the fade class (transition only under `prefers-reduced-motion: no-preference`) and keep the undo icon visible on `.todos-list .todo.done` (design decisions 3 and 5); verify in 3.1.
- [x] 2.2 At the end of `web/static/app.js`, add the undo window (decisions 1 to 4), and update `data-position` in the todo lists' `onEnd` (decision 6); verify in 3.1.
- [x] 2.3 Raise the limit in `TestAppJSSizeBudget` (`internal/links/links_test.go`) as far as needed, on top of any raise `fix-form-input-loss` has made (decision 8); verify with `./build.sh test`.
- [x] 2.4 Add a short `NOTES.md` entry on the undo window, like those of earlier changes; verify it contains no times of day.

## 3. Integration checks

- [x] 3.1 Check in a real browser against the compose stack on localhost. Port 8080 may be in use by the user's deployment, which must not be stopped: if so, run a copy of `compose.yaml` with another host port under its own project name (`-p`), and do not commit the copy. Verify:
  - a todo marked done lingers at its position with a visible undo icon, and is already done in a second tab
  - undo restores it as a normal todo
  - it still lingers after another todo is added, and leaves 60 seconds after it was marked done
  - at expiry it fades and appears at its place under "Show completed"; with reduced motion emulated it moves without a fade
  - it waits while hovered, focused, being edited, or while a todo is dragged
  - dragging with a lingering row in the list keeps the new order after a reload
  - with JavaScript disabled, a done todo goes straight to the completed section
- [x] 3.2 Run `./build.sh lint`, `./build.sh test` and `./build.sh scan`; verify all pass.
