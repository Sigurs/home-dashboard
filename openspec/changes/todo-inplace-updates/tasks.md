# Tasks

Start only when `fix-form-input-loss` (including the removal of the top bar's +),
`todo-done-undo-window` and `edit-stale-test-usability` are implemented. Archive after them.

## 1. Go tests

- [x] 1.1 In `internal/links/links_test.go`, change `TestIndexFormsSubmittedByScript`: a form is also submitted by the script when it is inside `<section class="nc-panel todos"`, so all todo forms, including delete and done, are expected; check that `app.js` contains the string `.todos form`; verify that it fails before 2.1 and passes after
- [x] 1.2 Add an index template test for the markup the script relies on: exactly one `section` with class `todos`, containing one `.todo-add`, one `#show-completed` when a completed todo exists, and per row of each kind a `data-id`, a `data-position`, one `.item-edit` and forms with the actions `/todos/N`, `/todos/N/done` and `/todos/N/delete`, each once on the page; verify that it passes without a template change
- [x] 1.3 Raise the limit in `TestAppJSSizeBudget` to at most 450 with the reason in its comment (design decision 7); after group 2, lower it to the next multiple of ten; verify with `./build.sh test`

## 2. Script and style

- [x] 2.1 In `app.js`, extend the submit listener to todo forms and replace the panel's content (decisions 1 and 2), with the todo lists' SortableJS setup in its own function; update the comments that say every change loads the page; verify in 3.2
- [x] 2.2 Set the focus (decision 3); verify in 3.3
- [x] 2.3 Add the request chain, the wait for a drag and for the order request, `data-busy` with its `app.css` rule, and the double-click guard (decision 4); verify in 3.4
- [x] 2.4 Change the undo block (decision 5): entry on success, repeatable placement, `isConnected`, storage errors; correct its comments; verify in 3.5
- [x] 2.5 Show a failed toggle or delete in the row, with its `app.css` rule (decision 6); verify in 3.6
- [x] 2.6 Add a dated `NOTES.md` entry: panel updates in place, the order of requests, the newer-HTML case, the line limit; correct the undo entry there, which says that every form reloads and that blocked site data disables the undo window; verify that it has no times of day

## 3. Browser checks

- [x] 3.1 Start a separate test stack. Port 8080 is the user's running deployment and must never be touched: use a temporary copy of `compose.yaml` in the project root with host port 18080 and its own project name (`podman-compose -p home-dashboard-inplace -f <copy> up -d --build`); verify that `http://localhost:18080/healthz` returns 200. Run 3.2 to 3.7 in Chromium and Firefox, in a container, delaying or failing requests through the browser's request interception
- [x] 3.2 Verify every scenario of "Todo changes update only the panel". For each action check that a marker set on `window` survives, that exactly one POST is sent, and that the panel equals that of a fresh page. Include completing the first todo and reopening the last completed one (the disclosure appears and disappears), and deleting the last todo ("No todos yet.")
- [x] 3.3 Verify every scenario of "Panel updates keep unsaved input" and "Focus after a panel update"; also typing in an open edit form and in the quick-add row while an update arrives (value, focus and caret stay), and a second open edit form
- [x] 3.4 Verify every scenario of "Quick successive todo changes": first answer slower than the second, a click right after a drop whose order request is slow, no drag starting while `data-busy` is set, and dragging after ten updates sends one order request
- [x] 3.5 Verify every scenario of the undo window, with a shifted browser clock where useful: several updates within the window leave one copy of the row and one fade; a row held past its end by hover or an open edit form stays through an update of another todo; it ends 60 seconds after it was marked done; blocked site data
- [x] 3.6 Verify every scenario of "Failed toggle or delete is shown at the todo": offline, 403, 500, a redirect to `/?error=…` with HTML in the message (shown as text), no answer for 10 seconds; look at the message in the row at 1500 px and 390 px
- [x] 3.7 Verify that short links, bookmarks, groups and checks still load the page once after a save and keep edit mode, that todo changes and saves work with JavaScript off, and that no CSP violation or script error was reported
- [x] 3.8 Rerun the browser scripts of the earlier changes (`formcheck.py`, `undocheck.py`, `usabilitycheck.py`, `refcheck.py`) after changing their expectations for todos from a page load to an update in place; change nothing else in them; verify that all pass in both browsers

## 4. Final checks

- [x] 4.1 Remove the test stack with its volumes (`down -v` for `home-dashboard-inplace` only) and the compose copy; verify that `git status` shows only intended files and the deployment on 8080 still answers
- [x] 4.2 Run `./build.sh lint`, `./build.sh test`, `./build.sh image` and `./build.sh scan`, and never `up`, `down`, `smoke`, `all`, `deploy` or `deploy-down`; verify that each exits 0 and there is no CRITICAL or HIGH finding
- [x] 4.3 Run `openspec validate todo-inplace-updates --strict`; verify that it passes
