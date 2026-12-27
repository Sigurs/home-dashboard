# Proposal

## Why

Checking a UI change by eye is slow. In the last one the implementation took about 21 minutes. About 8 of them
were spent waiting for the "last updated N min ago" notes, and the mock data, seeding and screenshot scripts
were written from scratch, as for the changes before it.

## What Changes

- New command `./build.sh visual`: starts a temporary stack with mock data, takes screenshots at 390, 1000, 1101
  and 1440 px (normal, edit mode, an open form, outdated notes), runs a few layout checks and removes the stack.
  The outdated notes take under a second instead of minutes.
- The images go to `tools/visual/out/`, which is gitignored.
- A new container image with headless Chromium, used only by this command. `./build.sh scan` scans it when it
  exists.

`visual` is not part of `./build.sh all` or CI: its main result is images for a person to look at, and CI would
have to build an 850 MB browser image on every push.

Out of scope: regenerating `docs/dashboard.png` (dropped by the owner), comparing images with stored ones, other
browsers, options for sizes or views, and the layout defects that already exist. The one the checks find, the "Cheapest" table that is too wide for its panel at
1101 px, is reported as known on every run and needs its own change.

## Capabilities

### New Capabilities

- `visual-check`: screenshots and layout checks of the page against mock data.

### Modified Capabilities

- `build-pipeline`: `build.sh` gets the subcommand `visual`, and the browser image is scanned.

## Impact

- New folder `tools/visual/`; `build.sh`, `.gitignore`, `.dockerignore`, `docs/guide.md`, `README.md`, `PLAN.md`,
  `NOTES.md`.
- New packages, in the browser image only: Chromium (headless shell), Python and the DejaVu fonts from Alpine,
  confirmed by the owner. The base image is the one already pinned for `snmpd`.
- No change to the app, its images, `compose.yaml`, `mockapi`, the database or Go dependencies.
