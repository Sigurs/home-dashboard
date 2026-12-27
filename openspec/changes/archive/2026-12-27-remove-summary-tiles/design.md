# Design

## Context

See proposal.md for the motivation. Above 800 px `main` scrolls and therefore clips what sticks out of
it. The tiles were its first row, so nothing important stuck out. Without them the first row is made of
panels, whose titles, "last updated" notes and edit controls sit on or above their top line.

## Goals / Non-Goals

**Goals:** no loss of information, and nothing clipped above the new first row.

**Non-Goals:** changes to `web/static/night-city`; a new look for other fields, buttons or panels.

## Decisions

**The count is computed in Go.** A small pure function in `internal/links` takes the check groups and
returns up and total, with the rule from `tiles.go`: up = total - down, so an unknown check counts as up.
`pageData` gets both numbers instead of `Tiles`. `checks.html` shows them after the title text when total
is not 0, as `nc-muted`, or in a new class with `var(--nc-red)` when up is less than total. The template is
also the fragment, so the count refreshes with the panel. Rejected: counting in the template, which is
hard to test.

**`main` always extends 0.6rem into the gap above it** (above 800 px):

```css
.dashboard-page main { margin-top: -0.6rem; padding-top: 0.6rem; }
```

This replaces the `:has(> .tiles.is-stale)` rule. The controls of a bookmark group start 0.95rem above
their panel, whose own margin is 0.6rem, so 0.35rem of them and their focus outline (4 px) would be
clipped. Titles would lose about 1 px of their background. The padding makes up for the margin, so nothing
moves. 0.6rem is also the smallest gap (short windows), so `main` never reaches under the top bar.

**The "last updated" note of the status checks panel is on its bottom line.** The count makes the title so
wide that a note opposite it covers the count in narrow columns (390 px, and from 1101 px). The other panels
keep theirs on the top line:

```css
.status-checks > .stale-note { top: auto; bottom: -0.6rem; }
```

Rejected: a shorter text or hiding the count, which would need a change in `app.js` or lose information.

**Grid:** the `tiles` area and its `auto` row go from both layouts above 800 px. The last row stays `1fr`.

**Top bar, in `app.css` only:**

```css
.chip { border-color: transparent; }
#search { border-color: transparent; background: var(--nc-track); }
```

A transparent border keeps the sizes. The hover fill of the links and the focus outline stay as they are.

**`ui-theme` spec:** the theme does not change and already lets a project override a component. The "One shape
language" requirement now says that it describes the theme's own styles.

**`mikrotik.Panel.Polled` is removed** with its test, because only the tiles read it, and so is the poller's
`lastPoll`, which only `Polled` read.

## Risks / Trade-offs

- [The search field is only a slightly lighter area, without a line] → Its placeholder and position identify
  it, and keyboard focus shows an outline. The placeholder has a contrast of 4.51:1 over the brightest colour
  of the scene, just above the required 4.5:1, so the fill must not become lighter.
- [When the check query fails, or right after a start, all checks are unknown and the title says that all are
  up] → Same rule as before; the unknown marks are directly below it.
- [Until the first router poll the tile said "waiting for the first poll"; the Wifi clients title shows 0] →
  Existing behaviour of the panel, for a few seconds after a start.
- [An open page from before the update requests `/fragment/tiles`, gets 404 and marks its tiles as outdated] →
  One page load fixes it.
