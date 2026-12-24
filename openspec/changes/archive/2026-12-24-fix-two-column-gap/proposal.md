# Proposal

## Why

In the two-column layout (801 to 1100 px, for example a vertical screen) there is empty space between
Pull requests and Wifi clients. Wifi clients shares a grid row with Internet, so it cannot start before
status checks and electricity end. With a longer left column those two panels are stretched instead.

## What Changes

- From 801 to 1100 px the two columns are independent: wifi clients is directly below the pull request
  panel, and status checks, electricity, Internet and new devices are stacked on the right, each as tall
  as its content.
- The layouts above 1100 px and up to 800 px look the same as before.
- In the page source, new devices comes before wifi clients. This is the order for the keyboard and for
  screen readers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dashboard-server`: "Router panel placement" no longer aligns wifi clients with Internet from 801 to
  1100 px.

## Impact

- `web/templates/index.html`, `web/static/app.css`, a template test in `internal/links/links_test.go`,
  `NOTES.md`.
- No change to JavaScript, handlers, fragments, configuration or dependencies.
