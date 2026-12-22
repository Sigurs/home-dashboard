# Proposal

## Why

The dashboard works but looks plain and dated: flat boxes, bold purple headings,
emoji and text glyphs as icons, uneven spacing and barely readable grey text.
The owner wants it simple and beautiful, in Tokyo Night colours, with a little
transparency and pixel art, and wants to reuse the look in other personal tools.

## What Changes

- Add `night-city`, a self-contained theme folder: colour, spacing and type
  properties, base elements, generic components, 8x8 pixel icons and an original
  pixel-art Tokyo back street at night behind the page. Plain CSS and images,
  usable in another project by copying the folder.
- Give panels, buttons, fields and tiles flat fills and thin square lines instead of
  rounded boxes. A panel's title, with its pixel icon, sits in the top line.
- Describe the design in the theme folder (`DESIGN.md`), so that it can be applied to
  another tool without knowing this project.
- Reduce `app.css` to the dashboard's own layout and parts, built on the theme.
- Restyle every panel, form, popover and the about page. Layout, features and
  forms stay as they are.
- Show CPU, RAM and disk as small labelled meters instead of one text line.
  They turn yellow from 75% and red from 90%.
- Give status marks a different shape per state, not only a different colour.
- Replace emoji and text glyphs with the pixel icons.
- Make search hide the entries that do not match, which it was meant to do already.
- Make secondary text readable, and draw the charts more clearly.
- **BREAKING** (stylesheet only): the colour properties are renamed from `--bg`
  to `--nc-bg` and so on, and move from `app.css` to the theme.

Out of scope: routes, stored data, refresh behaviour, new settings, a light
theme, a separate repository or package, and changes to other tools.

## Capabilities

### New Capabilities

- `ui-theme`: the reusable visual theme: what it contains, how another project
  uses it, and its readability, motion and small-screen guarantees.

### Modified Capabilities

- `dashboard-server`: the Tokyo Night requirement points at the theme and its
  property names; the summary tiles use pixel icons instead of emoji.
- `host-metrics`: the metrics line becomes three labelled meters with warning
  levels.
- `status-checks`: the state of a check is readable without colour.

## Impact

- **Code**: `web/static/night-city/` (new), `web/static/app.css`, all templates,
  `internal/links/tiles.go` (icon names, shorter wifi text),
  `internal/checks/panel.go` (the three percentages as separate template values), `internal/electricity/panel.go`
  (bar width), and tests that match on markup or colour names.
- **Data and API**: none. The percentages are already stored.
- **Dependencies**: none added. No web fonts and no third-party art.
- **Page weight**: a page loads about 41 kB from the theme folder, of which the
  artwork is 26 kB. `app.css` shrinks from 29 kB to 13 kB.
- **Docs**: `NOTES.md`, `PLAN.md` §8 and the theme's own `README.md` and
  `DESIGN.md`.
