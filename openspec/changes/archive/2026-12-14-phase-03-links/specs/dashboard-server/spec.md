# Spec Delta

## MODIFIED Requirements

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200, rendered
from the embedded template with the data from the database: the short-link top
bar (with add control, search box, edit-mode toggle and about placeholder) and
the bookmark groups with their bookmarks. Editing controls SHALL be plain HTML
forms so that creating, editing and deleting entries works with JavaScript
disabled; search filtering and drag-and-drop reordering require JavaScript.

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet and contains
  the seeded short-link titles

#### Scenario: page works without JavaScript

- **WHEN** the index page is rendered
- **THEN** creating, editing and deleting entries is possible through HTML
  forms alone, with no JavaScript required

## ADDED Requirements

### Requirement: Security headers

Every HTTP response SHALL carry the security headers from PLAN.md §6:
`Content-Security-Policy: default-src 'self'; img-src * data:;
style-src 'self'; script-src 'self'`, `X-Content-Type-Options: nosniff` and
`Referrer-Policy: no-referrer`. Vendored scripts (SortableJS under
`web/static/vendor/`) are served from the same origin, so the `script-src
'self'` policy still allows them.

#### Scenario: headers are present on every response

- **WHEN** a client requests any path (page, static file, API or health)
- **THEN** the response contains the Content-Security-Policy,
  X-Content-Type-Options and Referrer-Policy headers with the §6 values

#### Scenario: vendored script is allowed by the CSP

- **WHEN** the page loads `/static/vendor/sortable/sortable.min.js`
- **THEN** the request is served from the same origin and is not blocked by
  the Content-Security-Policy