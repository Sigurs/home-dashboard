# Spec Delta: dashboard-server

## Purpose

The HTTP surface of the home dashboard: a health endpoint used by the compose
setup and a minimal index page that already carries the Tokyo Night theme all
later panels build on.

## ADDED Requirements

### Requirement: Health endpoint

The server SHALL serve `GET /healthz` and return HTTP 200 with an empty body
when the server is up. In phase 1 this is a static 200; the database ping that
gates it arrives in a later phase.

#### Scenario: health check succeeds

- **WHEN** a client sends `GET /healthz` to a running server
- **THEN** the response status is 200

### Requirement: Index page

The server SHALL serve `GET /` and return an HTML page with HTTP 200. In
phase 1 the page is an empty placeholder (no panels yet).

#### Scenario: index page is served

- **WHEN** a client sends `GET /` to a running server
- **THEN** the response status is 200
- **AND** the body is an HTML document that links the stylesheet

### Requirement: Tokyo Night theme

The index page SHALL be styled with the Tokyo Night palette from PLAN.md §8,
defined as CSS custom properties on the root element, using exactly those
colours (`--bg`, `--bg-dark`, `--bg-hl`, `--border`, `--fg`, `--fg-dim`,
`--comment`, `--blue`, `--cyan`, `--green`, `--yellow`, `--orange`, `--red`,
`--magenta`, `--teal`) and no other colour literals in the stylesheet.

#### Scenario: theme colours are custom properties

- **WHEN** the stylesheet `web/static/app.css` is served at `GET /static/app.css`
- **THEN** the response contains a `:root` block defining all fifteen Tokyo
  Night custom properties
- **AND** the stylesheet contains no colour literals outside that block