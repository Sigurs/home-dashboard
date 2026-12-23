# Tasks

Start only when `fix-form-input-loss` and `todo-done-undo-window` are implemented.

## 1. Edit mode stays on

- [x] 1.1 Raise the limit in `TestAppJSSizeBudget` to 380 with the reason in its comment (design decision 5); verify with `./build.sh test`, and again after group 3. If the file ends up longer, shorten this change's code first, and only then raise the limit and record why in `NOTES.md`
- [x] 1.2 Add `autocomplete="off"` to `#edit-toggle` in `web/templates/index.html`; verify with an index template test that fails without it
- [x] 1.3 Add `keepEditMode()`, its two callers and the one-shot read to `app.js` (decision 1); verify in 4.2

## 2. Outdated sections

- [x] 2.1 Change the `[data-refresh]` loop in `app.js` (decision 2): timeout, one failure path, `lastOk`, note and class; update the comment above it, which says a failed fetch just keeps the old content; verify in 4.3
- [x] 2.2 Add the `app.css` rules for `is-stale` and `.stale-note` (decision 2), without colour literals; verify in 4.3 that nothing moves and the note covers neither a title nor a tile's value at 1500 px, 1000 px and 390 px

## 3. Test a check

- [x] 3.1 Add `store.PrepareCheck` and use it in `CreateCheck` and `UpdateCheck` (decision 3); verify that the existing store and handler tests pass unchanged
- [x] 3.2 Add the route, slots, time limit and answer to `internal/checks/web.go`, and mention the route in the comment above `Register` if it no longer fits (the route changes no data); verify with 3.3
- [x] 3.3 Add handler tests in `internal/checks/web_test.go`, in the style of the existing ones:
  - up for a local HTTP server, whose body does not appear in the answer; down for a closed port
  - 400 with the validation message for target `172.20.1.1:80`, a bad timeout and `expect_status` `abc`; an empty name is accepted
  - `checks` and `check_results` hold the same rows as before and the reload channel is empty, after valid and invalid tests
  - with SNMP on and a silent agent as host, the agent receives no packet (reuse `silentAgent`)
  - with `maxTestTimeout` shortened, a server that never answers and a timeout of `10m` end at the limit, with the limit in the detail; the same for a silent ssh target
  - with all slots taken by a hanging server, the next request gets 429 and one after they end gets 200
  - a cancelled request context ends an http test early
  - a detail longer than 200 characters (ssh banner) is cut
  - add `/api/checks/test` to `TestCheckCrossOriginPOSTForbidden`
- [x] 3.4 Add the button and the output to both forms in `web/templates/checks.html` (decision 4); verify with a template test that both forms have one `type="button"` test control and one empty output
- [x] 3.5 Add the `app.css` rules and the two listeners in `app.js` (decision 4); verify in 4.4
- [x] 3.6 Describe the Test button in the README's section on checks, including that SNMP is not tested, and add a dated `NOTES.md` entry for all three features, the accepted SSRF risk and the new line budget; verify that neither has times of day

## 4. Integration checks

- [x] 4.1 Start a separate test stack. Port 8080 is the user's running deployment and must not be stopped, so never run `./build.sh up`, `smoke`, `all` or `down`. Use a temporary copy of `compose.yaml` in the project root with host port 18080 and its own project name (`podman-compose -p home-dashboard-usability -f <copy> up -d --build`); verify `http://localhost:18080/healthz` returns 200
- [x] 4.2 In a real browser (Chromium and Firefox, in a container), verify every scenario of "Edit mode survives a change", with `fetch` forms (add, edit), browser forms (delete, done toggle, import) and site data blocked; also that a todo marked done in edit mode still gets its undo window
- [x] 4.3 In the browser, verify every scenario of the three `dashboard-server` requirements: `podman stop` and `podman pause` the test stack's own dashboard container and start it again; block one request for the single failure; answer 500 through the browser's request interception. A shifted browser clock may replace the long waits. Check that popovers in a marked section open normally in edit mode, also at 390 px
- [x] 4.4 In the browser, verify every scenario of "Check can be tested before saving" in the add and an edit form, a long detail that wraps without widening the popover, a detail with HTML shown as text, that Enter still saves, and that no button shows with JavaScript off. Targets inside the stack: `http://mockapi:8081`, `db:5432`
- [x] 4.5 Verify that the browser reported no CSP violation or script error in 4.2 to 4.4 and that the test stack's log contains no tested target
- [x] 4.6 Remove the test stack with its volumes (`down -v` for `home-dashboard-usability` only) and the compose copy; verify that `git status` shows only intended files and the deployment on 8080 still answers
- [x] 4.7 Run `./build.sh lint`, `./build.sh test`, `./build.sh image` and `./build.sh scan`; verify that each exits 0 and there is no CRITICAL or HIGH finding
- [x] 4.8 Run `openspec validate edit-stale-test-usability --strict`; verify that it passes
