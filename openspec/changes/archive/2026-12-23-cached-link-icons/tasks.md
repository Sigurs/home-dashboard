# Tasks

Icon sites in tests are `httptest` servers; no test uses the internet.

## 1. Letter badge for early failures

- [x] 1.1 In `web/static/app.js`, load icons that already failed again after registering the error listener (design Decision 5), remove `loading="lazy"` from both icons in `index.html`, and raise the limit in `TestAppJSSizeBudget` to 460 with its reason; verify the test passes and the rendered page contains no `loading="lazy"`

## 2. Store

- [x] 2.1 Add `migrations/006_link_icons.sql` and `internal/store/icons.go` with functions to save an icon, get one by hash, list hash and fetch time per address, and delete the icons whose address is not in a list; verify database tests cover the upgrade from version 5, saving over an existing row, an unknown hash, an unchanged export, and that an empty list deletes everything (a nil Go slice becomes SQL `NULL` and would delete nothing)

## 3. Fetching

- [x] 3.1 Move `faviconURL` to the new package `internal/icons`, exported, and write the fetch of one icon there with the limits of design Decision 3; verify tests cover every scenario of "Limits on fetched icons" and "Icon requests are restricted", each accepted type, four redirects, a redirect target that receives no `Referer`, and the real address check with IPv4, IPv6 and IPv4-in-IPv6 addresses
- [x] 3.2 Write the cycle and its loop (design Decision 2) with one log line per cycle (Decision 6, following the `logging-best-practices` skill), and start it in `cmd/dashboard/main.go`; verify tests cover every scenario of "Icons are fetched in the background" and "Icon logging reveals no addresses", that a fresh icon is not requested again, that a failed link query deletes nothing, and that the loop stops with its context

## 4. Serving

- [x] 4.1 Add `GET /icons/{hash}` to `internal/icons` and register it; verify tests cover the headers, including `nosniff` and the unchanged Content-Security-Policy, and 404 for an unknown hash, a non-hex value and an address
- [x] 4.2 Let the page reference stored icons and fall back to the direct address, and signal the loop after a short link or bookmark is created or edited and after an import; verify tests cover a stored and a missing icon for both kinds of link, a failed icon query, and a signal after each of these changes but not after a rejected one
- [x] 4.3 Describe in the README that the server requests the linked sites' icons daily and which icons load directly, and record the decisions and accepted risks in `NOTES.md`; verify both match the limits in the code

## 5. Integration checks

- [x] 5.1 Check in Chromium in a container, with the dashboard, a database and a small icon site on a separate podman network without published ports, so that the running deployment is not touched; verify that stored icons come from the dashboard's address and from the browser cache on the second load, that an icon that failed before a delayed `app.js` gets its badge, that a slow working icon keeps its image, and that an SVG icon still shows
  - Note: Chromium 161, on an internal podman network. As a control, the same page without the new loop left the early failure blank. SVG icons with a size, with only a `viewBox` and with neither all kept their image.
- [x] 5.2 Run `./build.sh lint`, `test`, `image` and `scan`; verify each exits 0 and report any CRITICAL or HIGH finding with CVE, package, installed and fixed version
  - Note: each exits 0; the scan has no CRITICAL or HIGH finding.
- [x] 5.3 Run `./build.sh smoke`; it needs host port 8080, which the deployment stack `home-dashboard-deploy` uses, so ask the user before stopping that stack; verify it exits 0
  - Note: the user approved stopping the deployment for this run; it was started again afterwards and is healthy.
- [x] 5.4 Run `openspec validate cached-link-icons --strict`; verify it reports the change as valid

## Workflow follow-up

- After deployment the user checks that the top bar and bookmark icons appear with the page.
- Archive the change after review and sync the deltas into the main specs.
