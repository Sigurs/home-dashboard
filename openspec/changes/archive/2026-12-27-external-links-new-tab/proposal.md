# Proposal

## Why

Following a link replaces the dashboard, so the owner has to navigate back. The dashboard is meant to stay open.

Enter in the search box can also open the wrong bookmark: a search for "PostgreSQL" opens "Go documentation", which the filter has hidden, because it comes first in the same group.

## What Changes

- Short links, bookmarks and pull requests open in a new tab.
- Enter in the search box opens the first match in a new tab, as the web-search fallback already does.
- Enter opens the first visible match, not a bookmark the filter has hidden. When only a group's name matches, it still opens that group's first bookmark.
- The about page, the link back to the dashboard and the JSON export stay in the same tab.
- No setting. The owner's own services count as external: they leave the dashboard.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `links-bookmarks`: short links, bookmarks and the search match open in a new tab; Enter opens the first visible match.
- `github-prs`: pull requests open in a new tab.

## Impact

- `web/templates/index.html` (two links), `web/templates/prs.html` (two links), `web/static/app.js` (the Enter handler, a few lines).
- `internal/github/github_test.go` matches the old link HTML literally; `internal/links/links_test.go` gets a check.
- No change to routes, headers, CSS, configuration or dependencies.
