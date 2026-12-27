# Design

## Context

See proposal.md for the motivation. The approach was tried with a throwaway prototype with podman
5.7 and podman-compose 1.5; the numbers below are from it.

`app.js` keeps `lastOk = Date.now()` per live section and polls with a recursive `setTimeout`. Only a failed poll
adds the note, and only when `Date.now() - lastOk >= max(3 * interval, 60000)`. The longest interval is 60 s, so
all six sections are outdated after 180 s. Edit mode skips the poll.

## Goals / Non-Goals

**Goals:** one command, under 2 minutes without the first build of the browser image; no trace left behind; no
change to the app.

**Non-Goals:** pixel comparison (chart, dates and ages depend on the current time), running in CI or with Docker.

## Decisions

**Outdated notes: Chromium's virtual time, with the fragment requests blocked.** Over the DevTools protocol:

1. `Network.enable` and `Network.setBlockedURLs` with `*/fragment/*`: every poll fails at once.
2. `Emulation.setVirtualTimePolicy` with `policy: "advance"` and `budget: 200000` (ms). It moves `Date.now()` and
   the timers together, so the polls of `app.js` run as they are.
3. Wait until the number of `.is-stale` elements equals that of `[data-refresh]`, then resize for each width.

In the prototype all six sections showed "last updated 3 min ago" after 0.4 s. When the budget is used up the
page's clock stands still, so this comes last; resizing and screenshots still work. Rejected: replacing
`Date.now` with a script (the refresh timers would still take 3 real minutes, so `setTimeout` would need a
replacement too), stopping the server and waiting (the 8 minutes), and a test hook in `app.js`.

**Reuse `mockapi`, no second mock.** It already serves router, prices and pull requests, including hard cases (a
long title, HTML in a title, every status), and stays the single source of truth that `build-pipeline` requires.
What it cannot provide is history. `seed.sql` fills it directly: links, bookmarks, todos, 7 checks with 24 h of
results (one down, three with CPU, RAM and disk) and 24 h of traffic. All times are relative to `now()`. The
checks have the interval `0s`, which the scheduler refuses to run, so the seeded results stay the latest.
The prototype needed no restart after seeding. Rejected: `mock.py` of the last run. It has nicer prices and more
wifi clients, but is 66 lines that must follow every API change.

**Own compose file and project.** `tools/visual/compose.yaml` with `-p home-dashboard-visual`: `db` (the pinned
image, data on tmpfs, no volume), `mockapi` and `dashboard` (image tags `:visual`, so the owner's `:local` tags
are not replaced), hardened as in `compose.yaml`, on one `internal: true` network without published ports.
`down -v` for this project runs first, for leftovers of a killed run, and in an `EXIT` trap. Rejected: an override
of `compose.yaml`, which cannot reliably remove its port and volume with podman-compose.

**Order in `cmd_visual`:** build the browser image, build the app images one at a time (podman-compose builds them
in parallel otherwise and compiles the shared stage twice: 80 instead of 57 s), clean up, trap, `up -d`, wait for
`/dashboard healthcheck` in the container (at most 60 s; the migrations are done then), run `seed.sql` with `psql`
in `db`, run the browser container (at most 120 s). The clean-up removes the browser container first, because it
would keep the network in use. An `INT` trap exits: `podman exec` ends normally on Ctrl-C, and bash would go on.

**Files in `tools/visual/`:**

| File | Content | From the last run |
|---|---|---|
| `Containerfile` | the browser image | new |
| `compose.yaml`, `config.yaml` | the stack | `up.sh`, `vis.yaml`, but with `mockapi` |
| `seed.sql` | mock history, with `generate_series` | `seed.py`, without its devices |
| `cdp.py` | DevTools client using only the standard library: starts Chromium, a small WebSocket client, `js`, `size`, `shot` | `cdp.py`, without `key`, `move` and `click`; waits for the page instead of sleeping |
| `check.py` | views, checks | `shots.py`, `edit_t.py`, `stale.py`, reduced |

`live.py`, `ov.py`, `app.sh` and the measurements of single changes are not taken over. If the temporary files
are gone, this section is enough to write them again.

**Checks.** Each prints `PASS`, `FAIL` or `KNOWN` with width, view and the elements concerned. One `FAIL` makes
the command fail, after all images are written.

- *Width* (normal, edit, outdated): the page does not scroll sideways, and neither does `main`, which is the
  scrolling area above 800 px. The offenders are the innermost elements that end right of it.
- *Titles* (normal, outdated): the text boxes of all `.nc-title` and `.stale-note` do not intersect. Text, not
  element boxes: at 1101 px the padding of the electricity note touches its title without covering text.
- *Controls* (edit): for every visible `.nc-iconbtn` and `.drag-handle`, scrolled into view, the element at each
  of its corners is the control itself.
- *Form* (form): the open form is inside the window.

The prototype passed on the current page except for the known defect below. It failed as it should for a removed
`main` margin (controls), the status checks note back on the top line (titles) and a too wide group (width).

**Known defect.** At 1101 px the "Cheapest" table of the electricity panel is wider than its panel, so `main`
scrolls sideways. `check.py` has one entry for exactly this table at this width. It prints `KNOWN` and does not
fail; anything else that is too wide fails. If the defect does not occur any more, the entry itself fails, so the
change that fixes it has to remove it. Rejected: failing until it is fixed (a command that always fails is
ignored), and skipping the check at 1101 px (hides new defects).

**The browser image: Alpine, already pinned in the `Dockerfile` for `snmpd`.** Prototype, all with
`chromium-headless-shell`, Python and DejaVu fonts:

| Base | Size | Trivy CRITICAL / HIGH |
|---|---|---|
| `alpine:3.25` (chosen) | 854 MB | 0 / 0 |
| `debian:13` | 734 MB | 8 / 73, none with a fix |
| the pinned `golang:1.27-trixie` | not built; the base alone is 914 MB | at least Debian's |

Alpine adds no base image and passes the project's scan without exceptions. As for `snmpd`, `apk upgrade` runs
in the build and the packages have no fixed versions.

**The browser container** runs like `tools/scene`: `--read-only`, tmpfs on `/tmp`, `--cap-drop=ALL`,
`no-new-privileges`, the caller's UID with `--userns=keep-id`, only `tools/visual` read-only and `out/` writable,
on the internal network of the stack. It also worked with a random UID. Chromium needs `--no-sandbox` there;
it opens only our own page and has no way to the internet.

**Trivy.** `cmd_scan` adds `home-dashboard-visual:local` to its image list when that image exists. CI never builds
it, so CI does not change. `trivy fs` covers the new folder already.

**Build context.** `.dockerignore` gets `tools/visual`, so neither the images nor script changes invalidate the
build cache of the app. The browser image has `tools/visual` as its context and copies nothing from it.

## Risks / Trade-offs

- [Virtual time is an experimental part of the DevTools protocol] → `check.py` waits at most 10 s for the notes and
  then fails with a clear message, so a change in Chromium cannot pass unnoticed.
- [Trivy knows few of Chromium's own CVEs in Alpine, so 0 findings is not proof] → The browser only opens our page
  on an internal network. Rebuilding the image without cache updates it.
- [A run is about 60 s after a source change and 33 s without one; up to 10 s of it is the wait for the first traffic
  rate, which needs two polls and a refresh] → Within the target.
- [Two runs at the same time disturb each other] → Accepted; the project name is fixed so leftovers can be removed.
- [Every app build leaves an untagged 1.2 GB build stage in podman, as `up` does] → Not changed here; the owner can
  run `podman image prune`.

## Owner's answers

1. **Base image and packages:** confirmed, the pinned `alpine:3.25` with `chromium-headless-shell`, `python3` and
   `font-dejavu`. Pillow was only needed for the README picture and is not installed.
2. **README picture:** dropped. The command has no argument and `docs/dashboard.png` stays as it is.
