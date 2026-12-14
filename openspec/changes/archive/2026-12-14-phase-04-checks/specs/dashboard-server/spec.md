# Spec Delta

## MODIFIED Requirements

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with add control, search box, edit-mode toggle and about placeholder),
the bookmark groups with their bookmarks, and the server-rendered status
checks panel (one row per configured check: status dot, name, last latency,
24 h uptime %; grouped by the check's optional `group` field). Editing controls
SHALL be plain HTML forms so that creating, editing and deleting entries works
with JavaScript disabled; search filtering and drag-and-drop reordering require
JavaScript.

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet and contains
  the seeded short-link titles

#### Scenario: status checks panel is present

- **WHEN** the index page is rendered with checks configured
- **THEN** the body contains the status checks section with one row per
  configured check
- **AND** the page no longer lists status checks among the panels that
  "arrive in later phases"

#### Scenario: page works without JavaScript

- **WHEN** the index page is rendered
- **THEN** creating, editing and deleting entries is possible through HTML
  forms alone, with no JavaScript required