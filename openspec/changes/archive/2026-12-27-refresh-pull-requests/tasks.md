# Tasks

## 1. Server

- [x] 1.1 In `internal/github/poller.go` add `cycle`, `Refresh` and the 10 s gap as in design.md, and use `cycle` in `run`. Verify with tests in `github_test.go`, run with `-race`: several `Refresh` calls during a blocked poll cause one search and all return after it; a call within the gap sends nothing, and one after it (set `lastEnd` back) polls again; during a rate-limit pause nothing is sent and the panel names the limit; a cancelled context does not stop the poll; without a token or accounts nothing is sent
- [x] 1.2 Add `Configured` to `github.Panel`. Verify: `PanelData` tests see it false without a token or accounts, and true before the first answer
- [x] 1.3 Add `POST /prs/refresh` in `internal/links/links.go`, wrapped in `s.cop`. Verify with handler tests: 303 to `/` after exactly one search, with a poller on a test server; 303 and no request when not configured; 403 for the origins in `TestCrossOriginPOSTForbidden`, and with the configured poller no request

## 2. Theme

- [x] 2.1 Add the `refresh` icon to `icons.svg` (width 208, comment list) and its class to `night-city.css`, name it in `DESIGN.md`, and set version 1.2.0 in `README.md`, `DESIGN.md` and twice in `night-city.css`. Verify: `TestTheme*` pass, and `grep -rn '1\.1\.0' web/static/night-city` finds nothing

## 3. Page

- [x] 3.1 Add the button and form to `web/templates/index.html` and the two rules to `app.css`; correct the comment "no forms" in `prs.html` if it no longer fits. Verify: a render test finds both, with an `aria-label`, when configured and neither when not; `TestIndexFormsSubmittedByScript` still passes
- [x] 3.2 Change the refresh loop in `web/static/app.js` as in design.md and raise the budget in `TestAppJSSizeBudget` to 480 with a reason in its comment. Verify: the test passes
- [x] 3.3 Describe the icon and the 10 seconds in `docs/guide.md` ("Good to know") and add an entry to `NOTES.md` under "Decisions". Verify: neither contains a time of day

## 4. Integration checks

- [x] 4.1 Run `./build.sh lint` and `./build.sh test`. Verify: both exit 0
- [x] 4.2 Run `./build.sh visual`. Verify: it exits 0, and the images at all four widths, normal and edit, show the icon right after the title, sharp, with the title at its old height
- [x] 4.3 In Chromium in a container against a temporary stack with mock data and a slowed-down `/graphql`, verify: Enter and Space on the icon work and focus stays on it; it is dimmed until the answer and a second click sends no second POST; only this panel changes, also in edit mode, and a revealed private row stays revealed; with the dashboard stopped it says "could not refresh"; with JavaScript off the page loads again. Then remove what was started
- [x] 4.4 Run `openspec validate refresh-pull-requests --strict`. Verify: it reports the change as valid

## Workflow follow-up

- Archive the change after review and sync the delta into the main spec. Check first whether another change has
  edited the same `github-prs` requirements, because a delta replaces the whole requirement.
