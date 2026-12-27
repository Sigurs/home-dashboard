# Tasks

## 1. Layout

- [x] 1.1 In `web/static/app.css` change the two-column media query to `max-width: 1279px`, and the two comments that name 1100 px; verify `grep -n 1100 web/static/app.css` finds nothing
- [x] 1.2 Add the rule that hides the sparkline in edit mode, as in design.md; verify in the images of 2.3 that it is hidden in edit mode only

## 2. Visual check

- [x] 2.1 In `tools/visual/check.py` replace 1101 by 1279 and 1280 in `SIZES`, remove `KNOWN` and simplify `check` as in design.md; verify `grep -rn KNOWN tools` finds nothing
- [x] 2.2 Update the texts: the `tidy` and `visual` rows in `docs/guide.md` (widths, no `KNOWN`), the `tidy` row in `PLAN.md` §10, and the usage line of `tidy` and the comment in `cmd_lint` in `build.sh` (`visual` writes its output folder)
- [x] 2.3 Run `./build.sh visual`; verify it exits 0 with only `PASS` and writes 20 images, and look at 390, 1000, 1279 and 1280 px in edit mode and the normal view: every scenario of the `dashboard-server` delta holds
- [x] 2.4 Run it again unchanged; verify it takes about 35 s, and state the time

## 3. Notes

- [x] 3.1 In `NOTES.md` add a short entry under "Decisions" (1280 px and why, the sparkline, the removed `KNOWN`) and leave the older entries as they are; verify it has no time of day

## 4. Integration checks

- [x] 4.1 Run `./build.sh lint` and `./build.sh test`; verify both exit 0
- [x] 4.2 Run `openspec validate narrow-column-layout --strict`; verify it reports the change as valid, and that `git status` shows no change in `web/static/night-city`

## Workflow follow-up

- Archive the change after review and sync the deltas into the main specs.
