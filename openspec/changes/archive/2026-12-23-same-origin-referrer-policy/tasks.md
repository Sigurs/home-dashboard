# Tasks

## 1. Header

- [x] 1.1 In `TestSecurityHeaders` (`internal/web/server_test.go`), expect `Referrer-Policy: same-origin`; verify that the test fails.
- [x] 1.2 Set the value to `same-origin` in `SecurityHeaders` (`internal/web/server.go`), with a short comment on why not `no-referrer` (it makes browsers send `Origin: null` with form posts); verify that the test from 1.1 passes (`./build.sh test`).
- [x] 1.3 Extend `TestCrossOriginPOSTForbidden` in `internal/links/links_test.go` to send every path with `Origin: null` as well as `http://evil.example`; verify that all get 403. `TestSameOriginPOSTWorks` already covers a matching `Origin` without `Sec-Fetch-Site`; verify that it still passes.
- [x] 1.4 Update the header value in `PLAN.md` §6 "Security headers" and in the "Index moved to `internal/links`" entry of `NOTES.md`. Replace the "Known limit, not new" bullet of the `fix-form-input-loss` entry with a pointer to a new dated entry for this change that gives the cause, the fix and why `null` is not trusted. Verify with `grep -n no-referrer PLAN.md NOTES.md` that only the description of the cause is left, and that no time of day was added.

## 2. Integration checks

- [x] 2.1 Check in Chromium and Firefox, in a container, against a temporary stack. Port 8080 is the user's running deployment: never stop, rebuild or use it. Run an uncommitted copy of `compose.yaml` under its own project name (`-p`), with no published port and its own image tags, and put the browser container on that stack's network. Open the page over plain http by service name (`http://dashboard:8080`) and by container IP. Do not use localhost, which would hide the bug. Verify for each browser and address:
  - the done toggle, a delete and an import from the form work and change the data
  - with JavaScript disabled, adding a todo works
  - the posts carry the page's real `Origin` and no `Sec-Fetch-Site`
  - a form on a page served from another origin, and one in a sandboxed iframe, get 403 and change nothing
  - a followed link to another origin arrives there without a `Referer`
- [x] 2.2 Remove the temporary stack with its volumes, its images and the copied compose file; verify that the user's deployment still runs and `git status` shows only the intended files.
- [x] 2.3 Run `./build.sh lint`, `./build.sh test`, `./build.sh image` and `./build.sh scan`; verify that all pass. Never run `./build.sh up`, `down`, `smoke`, `all` or `deploy`.
