# Spec Delta

## ADDED Requirements

### Requirement: Pull request panel on the index page

The index page SHALL show the pull request panel directly below the todos panel, in the same
column and with the same width, on every screen size. A long list SHALL scroll inside the
panel. The panel SHALL render without JavaScript.

#### Scenario: panel is present

- **WHEN** the index page is rendered, with GitHub configured or not
- **THEN** the body contains the pull request section with its rows or a message

#### Scenario: long list

- **WHEN** 40 pull requests are open
- **THEN** the panel keeps its maximum height and its list scrolls, also with the keyboard

## MODIFIED Requirements

### Requirement: Live fragment refresh

Every live section (the tiles row, status checks, electricity, internet,
wifi, health, new devices and pull requests — the recorded fragment set) SHALL be rendered
both inline on the index page and as a standalone HTML fragment at
`GET /fragment/<name>`, rendered from the same named template partial. Each
fragment endpoint SHALL be a read-only same-origin GET returning 200 with
the section's HTML; an unknown fragment name SHALL return 404. The electricity
fragment SHALL contain "c/kWh" (§10 smoke check 2). Live elements SHALL
carry `data-refresh="N"` and `data-fragment="<name>"` attributes; the client
script SHALL replace such an element's content with a fresh fetch of its
fragment every N seconds without piling up overlapping fetches, using only
same-origin requests (CSP-safe). Without JavaScript every section SHALL
still render server-side — the fragment refresh is progressive enhancement
only.

#### Scenario: fragments are served

- **WHEN** a client requests `GET /fragment/<name>` for a name in the
  fragment set
- **THEN** the response status is 200 and the body is that section's HTML
  (the electricity fragment contains "c/kWh" when prices are stored)

#### Scenario: unknown fragment name

- **WHEN** a client requests `GET /fragment/<anything-else>`
- **THEN** the response status is 404

#### Scenario: live elements advertise their refresh interval

- **WHEN** the index page is rendered
- **THEN** every live section element carries a `data-refresh` interval and
  a `data-fragment` name matching the fragment set

#### Scenario: fragments do not break the no-JS page

- **WHEN** the index page is rendered with JavaScript disabled
- **THEN** every section renders inline as it did before, and the fragment
  endpoints change nothing about that
