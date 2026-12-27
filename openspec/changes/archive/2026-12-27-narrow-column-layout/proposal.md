# Proposal

## Why

Just above 1100 px, where three columns start, each column is narrower than on a phone: check names in edit mode
wrap after one or two letters, todo titles break inside words, and the "Cheapest" table is wider than its panel, so
the page scrolls sideways. Check names break in edit mode on phones too.

## What Changes

- Three columns start at 1280 px instead of 1101 px. From 1101 to 1279 px the page now has two columns.
- In edit mode the rows of the status checks hide their sparkline, at every width.
- `./build.sh visual` takes its images at 390, 1000, 1279, 1280 and 1440 px, and no longer has a list of known
  defects.
- The spec and the documents no longer say that `tidy` is the only command that writes to the project: `visual`
  writes its output folder.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dashboard-server`: the width at which three columns start; names and prices fit their column.
- `visual-check`: the widths; no known defects.
- `build-pipeline`: which subcommands write to the project.

## Impact

- `web/static/app.css`, `tools/visual/check.py`, a usage line and a comment in `build.sh`, `docs/guide.md`,
  `PLAN.md`, `NOTES.md`.
- No change to templates, JavaScript, Go code, the `night-city` theme, configuration or dependencies.
