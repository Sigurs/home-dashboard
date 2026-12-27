# Tasks

## 1. Count in the Status checks title

- [x] 1.1 In `internal/links` add the pure count function from design.md with unit tests, taking over the cases of `tiles_test.go`: all up, several down, a warning and an unknown check count as up, no checks; verify they pass
- [x] 1.2 Add both numbers to `pageData` and show them in `web/templates/checks.html`, with a rule for the red class in `web/static/app.css`; verify render tests of `/fragment/checks` find a muted count with no check down, a red one with a check down, and no count without checks

## 2. Remove the tiles

- [x] 2.1 Delete `web/templates/tiles.html`, `internal/links/tiles.go` and `tiles_test.go`, the section in `index.html`, the `Tiles` field with its `buildTiles` call and `tiles` in `fragmentNames` (`internal/links/links.go`). In `fragments_test.go` remove `tiles` from the list and its two content checks, and add it to the unknown names; correct the comment about tiles in `mikrotik_test.go`; verify `/fragment/tiles` is 404 and the tests pass
- [x] 2.2 Remove `Polled` from `mikrotik.Panel`, the `lastPoll` fields that only it read, and its checks from `poller_test.go`, keeping the test's check of the requested paths; verify `grep -rnE 'Polled|lastPoll' internal` finds nothing
- [x] 2.3 In `web/static/app.css` remove the `.tiles` rules, the `tiles` grid areas with their row and all `.nc-stat` rules (`.nc-panel:not(.nc-stat)` becomes `.nc-panel`), and replace the `:has(> .tiles.is-stale)` rule with the one in design.md; add the rule for the note of the status checks panel; verify `grep -nE 'tile|nc-stat' web/static/app.css` finds nothing and each area named in a grid has an element and the reverse
- [x] 2.4 Remove `tiles` from the fragment list of the smoke check in `build.sh`; verify the list equals `fragmentNames`
- [x] 2.5 Update `PLAN.md` (the wifi client count, the layout sketch and the phase 7 row) and `NOTES.md` (an entry under "Decisions", and the tiles row in the visual check under "Owner must check by hand"); keep the older history in `NOTES.md`; verify neither addition contains a time of day

## 3. Top bar

- [x] 3.1 In `web/static/app.css` add the two top-bar rules from design.md; verify `git diff --stat web/static/night-city` is empty

## 4. Integration checks

- [x] 4.1 Run `./build.sh lint` and `./build.sh test`; verify both exit 0
- [x] 4.2 Run `./build.sh smoke`; verify it exits 0. It needs host port 8080 and recreates the local stack: if the owner's deployment (`home-dashboard-deploy`) uses the port, ask before stopping it
- [x] 4.3 Start the local compose stack, or a temporary one under its own project name and port if 8080 is in use, and add a check that is down (a tcp target where nothing listens). In Chromium in a container at 390, 1000 and 1440 px, verify the scenarios of the `dashboard-server`, `status-checks` and `links-bookmarks` deltas, the panel placement of "Router panel placement", and no horizontal scrolling
- [x] 4.4 At the same widths turn on edit mode; verify the controls of the first bookmark group and of the short links are fully visible and usable, also with the keyboard, and that an open form is not clipped
- [x] 4.5 At the same widths and at 1101 px (the narrowest three columns) stop the dashboard container until the panels are marked as outdated; verify each "last updated" note is fully visible and does not cover a title, the Status checks title with its count above all
- [x] 4.6 Regenerate `docs/dashboard.png` at the size of the current one (1500x1040 px at double resolution) from a stack with mock data only, including a down check; verify by looking at it that it shows no real names, addresses or tokens, and that the README's description still fits. Then remove what was started for these checks
- [x] 4.7 Run `openspec validate remove-summary-tiles --strict`; verify it reports the change as valid

## Workflow follow-up

- Archive the change after review and sync the deltas into the main specs.
