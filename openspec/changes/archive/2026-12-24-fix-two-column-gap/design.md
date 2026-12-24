# Design

## Context

See proposal.md for the problem. `main` is one grid whose named areas place every panel. At 801-1100 px the
left column spans the rows of checks and electricity, and wifi clients shares its rows with Internet and new
devices, so the heights of the two columns depend on each other. `.left-col` already wraps bookmarks, todos
and pull requests.

The approach was measured with a mock page that uses the real stylesheets, in headless Chromium at 1440,
1080, 1000 and 400 px with short and long left columns: the gap becomes the normal grid gap, and 1440 and
400 px are pixel-identical to before.

## Goals / Non-Goals

**Goals:** independent columns at 801-1100 px, without JavaScript.

**Non-Goals:** any visible change above 1100 px or up to 800 px; balancing the heights of the two columns.

## Decisions

**A wrapper that is a box only at 801-1100 px.** In `index.html`, checks, electricity, internet and devices, in
that order, go into `<div class="right-col">`; the wifi section follows the wrapper. In `app.css`:

- Default: `.right-col { display: contents; }`, so its panels stay items of the `main` grid and the other two
  layouts keep their rules.
- 801-1100 px: areas `"tiles tiles"` / `"left right"` / `"wifi right"` with rows `auto auto 1fr`, and

  ```css
  .right-col {
  	grid-area: right;
  	display: grid;
  	grid-template-columns: minmax(0, 1fr);
  	gap: var(--nc-gap);
  	align-content: start;
  }
  .right-col > * { grid-area: auto; }
  ```

  The reset is needed because the panels keep the area names of the wide layout. It has the same specificity
  as those rules, so it must come after them.
- Up to 800 px: `.router-devices { order: 1; }` keeps the order Internet, wifi clients, new devices.

**The last row is `1fr`.** It absorbs the extra height of the right column, which spans both rows. With `auto`
rows the browser would share that height between them, and the gap below the left column would return.

**Rejected:** CSS masonry (not widely supported) and a layout in JavaScript (more code, and panels would move
after loading).

## Risks / Trade-offs

- [The source order, used by the keyboard and screen readers, has new devices before wifi clients, unlike the
  visual order on phones] → Accepted: the panels are independent of each other.
- [Charts in the right column no longer grow with a long left column at 801-1100 px] → Intended; they keep
  their normal height.
