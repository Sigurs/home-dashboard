# Spec Delta

## MODIFIED Requirements

### Requirement: Tokyo Night theme

The index and about pages SHALL be styled with the shared theme, which defines
the Tokyo Night palette from PLAN.md §8 as CSS custom properties on the root
element, using exactly those colours (`--nc-bg`, `--nc-bg-dark`, `--nc-bg-hl`,
`--nc-border`, `--nc-fg`, `--nc-fg-dim`, `--nc-comment`, `--nc-blue`,
`--nc-cyan`, `--nc-green`, `--nc-yellow`, `--nc-orange`, `--nc-red`,
`--nc-magenta`, `--nc-teal`). Colours derived from them SHALL be custom
properties in the same block, and the stylesheets SHALL contain no other colour
literals.

#### Scenario: theme colours are custom properties

- **WHEN** the theme's stylesheet and `/static/app.css` are served
- **THEN** the theme's stylesheet contains a `:root` block defining all fifteen
  Tokyo Night custom properties
- **AND** neither stylesheet contains hexadecimal or `rgb()`/`rgba()` colours
  outside a `:root` block

### Requirement: Summary tiles row

The index page SHALL render a summary tiles row above the panels (§7), each with
a pixel icon: the current electricity price with its class label, ↓/↑ the current
WAN rx/tx rates in Mbit/s, the status checks up/total count plus the first
down check's name when any check is down, and the wifi client count plus
the new-devices count. The tiles SHALL be built server-side from the same
panel data the page renders (no re-query of the router) and SHALL degrade
individually: an unavailable or unreachable source renders "—" with a short
hint instead of failing the tile or the page.

#### Scenario: tiles render with data

- **WHEN** the index page is rendered with electricity prices, router rates
  and check results available
- **THEN** the body contains the tiles row with the price in c/kWh, the WAN
  rates in Mbit/s and the checks up/total count

#### Scenario: a source is unavailable

- **WHEN** the router is unreachable or a panel's data is unavailable
- **THEN** the affected tile(s) render "—" with a hint and the page still
  returns 200

## ADDED Requirements

### Requirement: Search hides what does not match

While the search box holds text, short links and bookmarks that do not contain it
SHALL NOT be visible, and neither SHALL a group in which nothing matches.

#### Scenario: filter by text

- **WHEN** the owner types text that matches one bookmark
- **THEN** only that bookmark and its group stay visible
- **AND** clearing the box shows everything again
