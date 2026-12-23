# Tasks

## 1. Forms keep their input

- [x] 1.1 Extend the handler tests in `internal/links`, `internal/checks` and `internal/todos` to parse `Location`: a rejected create and update go to path `/` with a non-empty `error` parameter, a successful one goes to exactly `/`; include an http check with target `172.20.1.1:80`; verify they pass without handler changes
- [x] 1.2 Add an index template test, with at least one short link, group, bookmark, check, active todo and completed todo, that every add and edit form carries a class the script selects (design decision 1) and no `data-confirm`, and that deletes, import and the done toggle are not selected; verify it fails when `nc-form` is removed from one form
- [x] 1.3 Add the submit listener to `app.js` as in design decision 1, and raise `TestAppJSSizeBudget` to 300 with the reason in its comment; verify that test passes
- [x] 1.4 Add the `app.css` rule for the message inside a form; verify in the browser that a long message wraps without widening the popover, in the check form, the add-group row and the todo quick-add row, at 1500 px and 390 px

## 2. No + in the top bar outside edit mode

- [x] 2.1 Remove the + label for `#edit-toggle` and its comment from `web/templates/index.html`, with its class, its `app.css` rule and its click listener in `app.js`; verify with an index template test that the pencil is the only label for `#edit-toggle` and that the short-link list keeps its add control
- [x] 2.2 Lower `TestAppJSSizeBudget` to fit the smaller file, and correct the line counts in `NOTES.md` and in `edit-stale-test-usability`; verify that the test passes

## 3. Checks

- [x] 3.1 Start a separate test stack for the browser check. Port 8080 may belong to the owner's deployment (project `home-dashboard-deploy`), which must not be stopped, and `compose.yaml` hardcodes that port. Use a temporary copy of `compose.yaml` in the project root with host port 18080 and its own project name (`podman-compose -p home-dashboard-formcheck -f <copy> up -d --build`); verify `http://localhost:18080/healthz` returns 200. Do not run `./build.sh up`, `smoke` or `all` while 8080 is in use
- [x] 3.2 In a real browser (Chromium and Firefox, in a container), submit the add-check form with target `172.20.1.1:80` and other fields filled in; verify that the form stays open with every value and the error, and that correcting the target stores the check
- [x] 3.3 In the browser, repeat a rejected submit for each other add and edit form, then with the network off, with a 403 or 500 response, with a double submit, and with a message containing HTML; verify the specs' scenarios, that only one request is sent, that the HTML shows as text, and that no CSP violation is reported
- [x] 3.4 In the browser, verify that the done toggle, delete with its prompt, and import still work, and that a rejected form at `/?error=…`, once corrected, ends at `/` without the old message
- [x] 3.5 With JavaScript off, verify that a rejected form redirects to the page with the error, and that the top bar shows no + in normal mode and one in edit mode, which opens the form
- [x] 3.6 Remove the temporary stack with its volumes (`down -v` for `home-dashboard-formcheck` only) and the compose copy; verify that `git status` shows only intended files and the deployment still answers
- [x] 3.7 Update the top bar `[+]` entry in `NOTES.md` and the sketch in `PLAN.md`, and add a dated entry for this change, including the new line budget; verify that no text describes the old behaviour as current
- [x] 3.8 Run `./build.sh lint`, `./build.sh test`, `./build.sh image` and `./build.sh scan` (scan reads the images that `image` builds); verify that each exits 0 and there is no CRITICAL or HIGH finding
- [x] 3.9 Run `openspec validate fix-form-input-loss --strict`; verify that it passes
- [x] 3.10 After the removal in group 2, repeat the browser checks of this change, `todo-done-undo-window` and `edit-stale-test-usability` in Chromium and Firefox against a fresh temporary stack, look at the top bar in both modes, and remove the stack as in 3.6; verify that all pass
