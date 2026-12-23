# Spec Delta

## MODIFIED Requirements

### Requirement: Security headers

Every HTTP response SHALL carry the security headers from PLAN.md §6:
`Content-Security-Policy: default-src 'self'; img-src * data:;
style-src 'self'; script-src 'self'`, `X-Content-Type-Options: nosniff` and
`Referrer-Policy: same-origin`. Vendored scripts (SortableJS under
`web/static/vendor/`) are served from the same origin, so the `script-src
'self'` policy still allows them.

The referrer policy SHALL let the dashboard's own forms pass the cross-site
write protection when the page is opened over plain http under any hostname or
IP address, and SHALL NOT reveal the dashboard's address to other sites. A
data-changing request with `Origin: null` SHALL be rejected with HTTP 403 when
it carries no `Sec-Fetch-Site` header.

#### Scenario: headers are present on every response

- **WHEN** a client requests any path (page, static file, API or health)
- **THEN** the response contains the Content-Security-Policy,
  X-Content-Type-Options and Referrer-Policy headers with the §6 values

#### Scenario: vendored script is allowed by the CSP

- **WHEN** the page loads `/static/vendor/sortable/sortable.min.js`
- **THEN** the request is served from the same origin and is not blocked by
  the Content-Security-Policy

#### Scenario: form submitted over plain http under a hostname or IP

- **WHEN** the page is opened over plain http under a hostname or IP address
  other than localhost and the browser itself submits one of its forms
- **THEN** the request is processed normally, with or without JavaScript

#### Scenario: opaque origin is refused

- **WHEN** a client sends a data-changing POST with `Origin: null` and no
  `Sec-Fetch-Site` header
- **THEN** the response status is 403 and no data changes

#### Scenario: outgoing link does not reveal the dashboard

- **WHEN** the user follows a link from the dashboard to another site
- **THEN** the request to that site carries no `Referer` header
