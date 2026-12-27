# Proposal

## Why

The pull request panel shows what the server last heard from GitHub, up to two minutes ago. After
merging or pushing, the owner wants to see the new state without waiting.

## What Changes

- A small refresh icon follows the "Pull requests" title. It makes the server ask GitHub at once and then
  updates only that panel. The icon is dimmed until the answer is there.
- Without JavaScript the icon submits a plain form, and the page loads again when GitHub has answered.
- The server never runs two polls at once, keeps to GitHub's rate-limit pause, and does not ask again within
  10 seconds of the last poll. Regular polling continues.
- Without a token or accounts the icon is not shown.
- The `night-city` theme gets a `refresh` icon and becomes version 1.2.0.

Out of scope: refresh icons for other panels, and any action on a pull request.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-prs`: a manual refresh. The rules "no form and no control" and "polling only on the timer" get this
  one exception.

## Impact

- `internal/github` (`poller.go`, `panel.go`), `internal/links/links.go`, `web/templates/index.html`,
  `web/static/app.js`, `web/static/app.css`, `web/static/night-city`, `docs/guide.md`, `NOTES.md`, and tests.
- New route `POST /prs/refresh`. No change to configuration, the database, logging or dependencies.
- The theme's README names this project as the home of the original, so the icon is added here. Copies in other
  projects are not touched.
