# Spec Delta

## ADDED Requirements

### Requirement: External links open in a new tab

Short links and bookmarks SHALL open in a new tab, with or without JavaScript, and the opened page
SHALL get no access to the dashboard's window. Links within the dashboard SHALL open in the same tab.

#### Scenario: short link or bookmark

- **WHEN** the user clicks a short link or a bookmark, with or without JavaScript
- **THEN** its address opens in a new tab without a `window.opener`
- **AND** the dashboard stays open in its own tab

#### Scenario: internal link

- **WHEN** the user follows the link to the about page, back to the dashboard, or to the JSON export
- **THEN** no new tab is requested

## MODIFIED Requirements

### Requirement: Search

The search box SHALL be focusable with the "/" key. Typing SHALL filter the
visible bookmarks and short links. Enter SHALL open the first visible match in
a new tab with `noopener`, and SHALL NOT open a link hidden by the filter while
another one is visible. When only group names match, so that no link is visible,
Enter SHALL open the first bookmark of the first matching group that has one.
When nothing matches, the page SHALL use the configured web-search fallback
instead of a hardcoded third-party URL: the index page SHALL expose the
configured `websearch_url` (the owner's SearXNG base URL, from trusted
config) as a `data-websearch` attribute on the search input, and the client
SHALL open `<base>/search?q=<URL-encoded query>` (SearXNG's standard
endpoint) in a new tab with `noopener`. When `websearch_url` is unset or
empty, the attribute SHALL be empty and Enter with no match SHALL do
nothing: local filtering only, no requests to any third party.

#### Scenario: "/" focuses search and filters

- **WHEN** the user presses "/" and types into the focused search box
- **THEN** only entries whose title or URL match remain visible

#### Scenario: Enter opens the first match

- **WHEN** the search box has at least one visible match and the user presses
  Enter
- **THEN** the first match opens in a new tab with `noopener`
- **AND** the dashboard keeps the search text and the filter

#### Scenario: Enter skips a hidden bookmark of the same group

- **WHEN** a group holds "Go documentation" and then "PostgreSQL manual", the
  user searches for "PostgreSQL" and presses Enter
- **THEN** "PostgreSQL manual" opens, not the hidden "Go documentation"

#### Scenario: Enter when only a group's name matches

- **WHEN** the search text matches the name of a group with bookmarks, but no
  short link or bookmark, and the user presses Enter
- **THEN** the first bookmark of that group opens in a new tab

#### Scenario: Enter with no match uses the configured web search

- **WHEN** no entry is visible, `websearch_url` is configured, and the user
  presses Enter
- **THEN** the browser opens `<base>/search?q=<query>` in a new tab with
  `noopener`, with the query URL-encoded

#### Scenario: Enter with no match and no configured URL does nothing

- **WHEN** no entry is visible, `websearch_url` is unset or empty, and the
  user presses Enter
- **THEN** nothing happens and no request is made

#### Scenario: the page exposes the configured URL

- **WHEN** the index page is rendered with `websearch_url` set, and again
  with it unset
- **THEN** the search input carries `data-websearch="<url>"` in the first
  case and an empty `data-websearch` attribute in the second
