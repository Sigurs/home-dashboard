# Tasks

Reference: the second mockup, `v2/`, with panel style C as the owner approved it
(`panel-c.html`, `edit-c.html`, `other-tool-c.html`, `panel-c.css`). Its files are the
starting point; styles A and B and the first mockup are superseded.

## 1. Theme

- [x] 1.1 Copy the mockup's `night-city/` folder to `web/static/night-city/` and make style C its only panel style; verify `GET /static/night-city/night-city.css` and its three image files return 200 with the right content types in a test
- [x] 1.2 Point `TestTheme` at the theme: fifteen `--nc-*` colours in `:root`, no hex or `rgb()/rgba()` literals outside `:root` in either stylesheet, and the same version in the CSS and README; verify the test fails when a literal is added and passes without it
- [x] 1.3 Add a test that every class and custom property in the theme has the `nc` prefix, and that its files contain no external URL other than the SVG namespace; verify it passes
- [x] 1.4 Write the theme's `DESIGN.md` and add a test that compares its properties, values and class names with the stylesheet in both directions; verify that the test fails on a wrong value and passes without it

## 2. Server-side values

- [x] 2.1 Give `CheckStatus` the three metrics as label and percentage, and keep `MetricsText` for the failure message only; verify with the existing table test extended for values, a missing value, a failed read and SNMP off
- [x] 2.2 Change the tiles' icons from emoji to icon names in `tiles.go`; verify `tiles_test.go` passes with the new names
- [x] 2.3 Draw price bars at full slot width; verify the electricity chart tests pass

## 3. Templates and app stylesheet

- [x] 3.1 Restyle the page shell, top bar, tiles, bookmarks and about page with theme classes and icons; verify `./build.sh test` passes and every icon-only control still has an `aria-label`
- [x] 3.2 Restyle the todos, including the two-line row on phones; verify add, edit, done, delete, drag and "Show completed" by hand in the test stack
- [x] 3.3 Restyle the status checks with status shapes and `<meter>` elements; verify with a template test for values, "—", failure text, a private name and an escaped disk name
- [x] 3.4 Restyle the electricity, internet, wifi, health and new-devices panels; verify the "no data", "router unreachable" and stale states render styled
- [x] 3.5 Reduce `app.css` to dashboard-only rules and remove rules no template or `app.js` uses; verify that every class selector left in it appears in a template, Go file or `app.js`
- [x] 3.6 Update `app.js` only where a class it creates or looks for was renamed; verify `TestAppJSSizeBudget` passes and the badge, chart tooltip, search, blur reveal and drag still work

## 4. Checks in the browser

- [x] 4.1 Take before and after screenshots of the test stack at 1500, 390, 1920, 2560 and 3440 px, plus edit mode with an open popover and the about page; verify by looking at each for overlap, clipping, unreadable text, and a scene that covers the width with its main subject visible
- [x] 4.2 Check that the page fits a 1920x950 window without scrolling with the test stack's data, and scrolls cleanly with ten SNMP checks; verify with screenshots
- [x] 4.3 Check Chromium and Firefox, with JavaScript off, reduced motion and keyboard-only use; verify that forms work, nothing animates and focus is always visible
- [x] 4.4 Check drag, search, edit popovers, blur reveal and live refresh in a real browser with a script; verify that each works and that search hides entries
- [x] 4.5 Verify that the browser reports no CSP violation on the index and about pages
- [x] 4.6 Calculate worst-case contrast from the final colours; verify that all text on panels is at least 4.5:1
  - Result, text over the scene's brightest colour: on panels from 5.6:1 (red) and 5.9:1 (blue) to 9.2:1 (normal text), muted text 6.0:1; on a hovered row at least 4.7:1 (red); in titles, popovers and alerts at least 6.4:1; main button 7.1:1. Panel and field lines are 1.7 to 2.0:1 on purpose, as `DESIGN.md` says.
- [x] 4.7 Render the mockup's second tool against the final theme folder; verify that it is fully styled without any other stylesheet

## 5. Documentation and project checks

- [x] 5.1 Update `PLAN.md` §8 and add a dated `NOTES.md` entry with the owner's choices (night street scene, thin-line panels with icons in the titles, reusable theme) and the rejected ideas and the split between the stylesheets; verify that no text still describes the old property names as current
- [x] 5.2 Run `./build.sh all` (lint, tests, images, Trivy, smoke); verify exit code 0 and no CRITICAL or HIGH finding
  - Result: the five steps ran separately, each with exit code 0; Trivy found no CRITICAL or HIGH vulnerability (it reports only those).
- [x] 5.3 Run `openspec validate ui-refresh --strict`; verify that it passes
