# Proposal

## Why

Icons in the top bar and the bookmarks appear later than the rest of the page, and sometimes not at
all. The browser fetches each one from its own site: 160–290 ms per icon against 21 ms for the page
(measured 2026-12-23), and two of three sites allow no lasting caching. An icon that fails before
`app.js` runs also stays blank instead of becoming a letter badge.

## What Changes

- The server fetches the icons in the background, stores them in Postgres and serves them from the
  dashboard's own address, so browsers can keep them for good. The page never waits for a fetch.
- Icons are fetched at startup and after a link is added, edited or imported, and refreshed daily. A
  failed refresh keeps the last good icon.
- Without a stored copy, the page uses the icon's own address, as today. This applies until the
  first fetch, to sites the server cannot reach or does not trust, and to SVG icons.
- An icon that failed before `app.js` ran is replaced by its letter badge too.
- Icons no longer load lazily.

Out of scope: SVG icons from the dashboard's own address, finding icons declared in a site's HTML,
settings for any of this, and any change to the export format.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `links-bookmarks`: where icons come from, how they are fetched and refreshed, what the server
  accepts, and the badge for icons that failed early.
- `data-store`: a table for the stored icons.

## Impact

- New package `internal/icons`, `internal/store/icons.go`, migration `006_link_icons.sql` and route
  `GET /icons/{hash}`.
- Changed: `internal/links/links.go`, `cmd/dashboard/main.go`, `web/templates/index.html`,
  `web/static/app.js` and its line budget, `README.md`, `NOTES.md`.
- New outbound connections: the server requests an icon from the site of every link. Until now only
  the browser did.
- No new dependency, no new setting. The security headers stay as they are.
