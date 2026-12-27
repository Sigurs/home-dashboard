# Tasks

If they still exist, copy the sources from `/tmp/claude-1001/s/166383880279/scratchpad/` first, then reduce them as
in the table in design.md: `proto/` is the prototype (`vis/cdp.py`, `vis/check.py`, `compose.yaml`,
`config.yaml`), `apply/` the last run (`cdp.py`, `seed.py`, `edit_t.py`, `stale.py`). Otherwise write them from
design.md.

## 1. Stack with mock data

- [x] 1.1 Add `tools/visual/compose.yaml` and `config.yaml` as in design.md; verify `podman-compose -p home-dashboard-visual -f tools/visual/compose.yaml up -d --build` gives a healthy dashboard, `podman port` shows no port and `podman volume ls` no new volume
- [x] 1.2 Add `tools/visual/seed.sql`, the SQL version of `seed.py` without devices; verify that after running it the index page shows 6 links, 3 todos, "6/7 up" and a traffic chart, and that the file has no literal time of day

## 2. Browser

- [x] 2.1 Add `tools/visual/Containerfile` with the confirmed base and packages; verify it builds, `chromium-headless-shell --version` runs with a random UID, and state the size
- [x] 2.2 Add `cdp.py` and `check.py` with the four views at the four widths, waiting for loaded data instead of fixed sleeps where possible; verify 16 images are written, and look at each
- [x] 2.3 Add the outdated view with virtual time as in design.md; verify all live sections show the note in under 10 s and that the script fails with a clear message when the fragment requests are not blocked
- [x] 2.4 Add the four checks and the entry for the known defect; verify the unchanged page gives only `PASS` and `KNOWN`

## 3. Command

- [x] 3.1 Add `cmd_visual`, its usage text and its `case` entry to `build.sh`; add `tools/visual/out/` to `.gitignore` and `tools/visual` to `.dockerignore`; verify `./build.sh visual` exits 0 and `git status` shows only the intended files
- [x] 3.2 Add the browser image to the list in `cmd_scan` when it exists; verify `./build.sh scan` scans it without CRITICAL or HIGH findings, and still passes with the image tag removed
- [x] 3.3 Document the command: the `build.sh` table in `docs/guide.md`, one sentence in `README.md`, the table in `PLAN.md` §10, the base image use in §3, and a `NOTES.md` entry under "Decisions" (virtual time, known defect, not in `all`); verify none contains a time of day

## 4. Integration checks

- [x] 4.1 Measure `./build.sh visual` with an existing browser image, once unchanged and once after a change to `app.css`; verify both are under 2 minutes and state the times, and the time of the first image build
- [x] 4.2 Run it while the owner's local stack exists, without starting, stopping or rebuilding that stack; verify `podman ps -a`, `podman volume ls` and the IDs of the `home-dashboard*:local` and `:deploy` images are the same before and after, except for the new `:visual` images
- [x] 4.3 Break the layout temporarily in `app.css`, one at a time: remove the negative margin and the padding of `main`, move the note of the status checks panel to the top line, give `.group` a minimum width of 700px; verify each run fails in the matching check and still writes the images. Remove the overflow of the "Cheapest" table (`.windows { display: none; }`); verify the known-defect entry fails. Then restore the file and verify `git diff web` is empty
- [x] 4.4 Interrupt a run with Ctrl-C (SIGINT) while the stack is up, and make another one fail; verify no container or network of the project `home-dashboard-visual` is left either time
- [x] 4.5 Run `./build.sh lint` and `./build.sh test`; verify both exit 0
- [x] 4.6 Run `openspec validate visual-check --strict`; verify it reports the change as valid

## Workflow follow-up

- Archive the change after review and sync the deltas into the main specs.
- Propose a separate change for the "Cheapest" table at 1101 px, which also removes the known-defect entry.
