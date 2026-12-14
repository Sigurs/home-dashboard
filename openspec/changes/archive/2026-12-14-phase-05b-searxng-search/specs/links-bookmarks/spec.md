# Spec Delta: links-bookmarks

## MODIFIED Requirements

### Requirement: Search

The search box SHALL be focusable with the "/" key. Typing SHALL filter the
visible bookmarks and short links. Enter SHALL open the first matching entry.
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
- **THEN** the first match is opened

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