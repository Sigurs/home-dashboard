# Proposal

## Why

The four summary tiles repeat what the panels below them already show. Together with the outlined
short links and search field they also make the top of the page look like boxes inside boxes.

## What Changes

- The summary tiles are removed, and `/fragment/tiles` answers 404 like any unknown name.
- The Status checks title shows how many checks are up, for example "6/7 up": muted when none is down,
  red otherwise. Without checks there is no count.
- The top bar keeps its frame, but the short links and the search field in it lose their outlines. The
  search field gets a soft fill instead.

Where the information of the tiles is after this change:

| Tile | Panel |
|---|---|
| Price and class | Electricity cost |
| Download and upload rate | Internet |
| Checks up/total | Status checks title (new) |
| Name of the first down check | Status checks list, where it has a red mark |
| Wifi client count | Wifi clients title |
| New device count | New devices |

Out of scope: the reusable theme (its headline-number and pill components stay, as other tools may use
them), other panels, and form fields outside the top bar.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dashboard-server`: the page and the fragment set lose the summary tiles.
- `status-checks`: the panel title shows the up/total count.
- `links-bookmarks`: the look of the short links and the search field in the top bar.
- `mikrotik`: the client count no longer refers to a summary tile.
- `build-pipeline`: the smoke check no longer requests the `tiles` fragment.
- `ui-theme`: the common line of the components is a rule of the theme, which a project can override.

## Impact

- `internal/links` (`tiles.go` and `tiles_test.go` deleted), `internal/mikrotik` (fields only the tiles
  used), `web/templates` (`tiles.html` deleted, `index.html`, `checks.html`), `web/static/app.css`,
  `build.sh`, `PLAN.md`, `NOTES.md`, `docs/dashboard.png`, and tests.
- `README.md` and `docs/guide.md` do not mention the tiles; only the picture in the README changes.
- No change to JavaScript, the theme folder, configuration, the database or dependencies.
