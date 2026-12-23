# Tasks

## 1. Electricity title

- [x] 1.1 Change the heading in `web/templates/electricity.html` and the section's `aria-label` in `web/templates/index.html` to "Electricity cost"; verify a render test in `internal/links` finds both

## 2. Remove Router health

- [x] 2.1 Replace `Health.HasData` as the "a poll has landed" signal of the wifi and WAN tiles (`internal/links/tiles.go`) with a bool on `mikrotik.Panel`, set in `PanelData` when the snapshot's `lastPoll` is not zero; verify the existing tile tests for "waiting for the first poll" and "waiting for the first rate" pass with it, and that a `PanelData` test sees it false before and true after one successful poll
- [x] 2.2 Delete `web/templates/health.html`, its section in `index.html`, `health` in `fragmentNames` (`internal/links/links.go`) and the `.health` rules in `app.css`; update `fragments_test.go` and `mikrotik_test.go`; verify tests show that `/fragment/health` is 404 and the page has no "Router health"
- [x] 2.3 Delete what is then unused in `internal/mikrotik`: the `Health` and `HealthEntry` types, `Resource`, both client methods and their calls in `PollOnce`, the poller and snapshot fields `res` and `temp`, `parseTemperature`, `formatBytes`, `memoryText`, `parseByteCount`, `formatUptime`, and their tests. Keep `orDash`, `relTime` and `formatRate`. Point the client tests for Basic auth, redirects and an unreachable router at another client method instead of deleting them; verify they still pass and `grep -rnE 'Health|Resource|parseTemperature|formatUptime' internal/mikrotik` finds nothing
- [x] 2.4 Delete the `/rest/system/resource` and `/rest/system/health` fixtures and their shape tests, and point the fixture's missing-credentials test at a remaining path; verify a poller test records the requested paths and finds none under `/rest/system/`
- [x] 2.5 Remove `health` from the fragment list of the smoke check in `build.sh`; verify the list equals `fragmentNames`
- [x] 2.6 Update the README's description of the `read` policy, the panel table, REST paths and layout sketch in `PLAN.md`, and the code comments that say "four router panels"; add the decision to `NOTES.md` and correct its open real-router check; verify `grep -rniE 'router health|system/(health|resource)' README.md PLAN.md web internal` finds only tests that assert the absence

## 3. Layout

- [x] 3.1 In `web/static/app.css` remove `.router-health` and change the router rows of the grid areas, wide to `"left wifi internet"` / `"left wifi devices"` and medium to `"wifi internet"` / `"wifi devices"`; keep the order in `index.html`; verify every area named in the grids has a panel and the reverse

## 4. Integration checks

- [x] 4.1 Run `./build.sh lint`, `test`, `image` and `scan`; verify each exits 0 and report any CRITICAL or HIGH finding with CVE, package, installed and fixed version
  - Note: `lint`, `test` and `image` pass. `./build.sh scan` exits 1 solely on the owner's git-ignored `.env.local` (a token in it), not on this change; `go.mod` has no CVEs, and the three image scans run directly were clean.
- [x] 4.2 Run `./build.sh smoke`; verify it exits 0. It needs host port 8080, which the owner's running deployment (`home-dashboard-deploy`) occupies: ask the owner before stopping that deployment, and start it again afterwards or give the owner the command
- [x] 4.3 With the local stack up (same port, same permission as 4.2), check the page in Chromium in a container at 1440, 1000 and 400 px; verify the placement in the `dashboard-server` delta, no hole or overlap, a usable wifi table, and tiles with data; then run `./build.sh down`
- [x] 4.4 Run `openspec validate panel-polish --strict`; verify it reports the change as valid

## Workflow follow-up

- Archive the change after review and sync the deltas into the main specs. Check first whether another
  change has edited the same `dashboard-server` requirements, because a delta replaces the whole requirement.
