# Proposal

## Why

Owner requirement (recorded in NOTES.md, approved 2026-12-14): the search
box's web-search fallback — Enter with no visible local match (PLAN.md line
48: "Enter opens the first match or else a web search") — must open the
owner's own SearXNG instance, not the hardcoded Google URL phase 3 shipped.
The SearXNG base URL comes from the `SEARXNG_URL` environment variable (the
owner keeps it in a git-ignored `.env.local`; the repo never reads it). When
the URL is not configured, Enter-with-no-match does NOTHING: local filtering
only, no requests to any third party.

## What Changes

- New OPTIONAL top-level config key `websearch_url` (snake_case like
  `database_url`; recorded in NOTES.md). Empty/unset is valid and means "no
  web search"; there is no default. `config.example.yaml` uses
  `websearch_url: "${SEARXNG_URL}"`, which the existing `os.ExpandEnv`
  mechanism expands to the environment value — and to the empty string when
  the variable is unset (verified: Go's `os.ExpandEnv` replaces unset
  variables with ""; `internal/config` already documents and tests this for
  `DATABASE_URL`; a new end-to-end test covers `SEARXNG_URL` directly).
- Validation: a non-empty `websearch_url` must parse and be `http`/`https`
  with a host (a config typo must never become a `javascript:` URL). Reuses
  the phase-3 URL-validation idea (`store.ValidateEntry`); minimal inline
  check in `config.validate`.
- **Deliberate, owner-approved deviation**: `config.example.yaml` gains one
  optional line, so it is no longer the exact PLAN.md §9 example. Recorded
  in NOTES.md and here; PLAN.md itself is not edited (the orchestrator
  handles that conversation).
- Rendering: the index handler passes the configured URL into `pageData`;
  the template exposes it as `data-websearch="{{.WebSearchURL}}"` on the
  search input (empty attribute when unset). html/template attribute
  escaping only; no JS string injection.
- `app.js`: replace the hardcoded Google `SEARCH_URL` constant with the
  input's `data-websearch` value. Enter with no visible match: if the URL is
  non-empty, open `<base>/search?q=<URL-encoded query>` (SearXNG's standard
  endpoint) in a new tab via `window.open(..., "_blank", "noopener")`; if
  empty, do nothing. The first-match behaviour is unchanged. The ~150-line
  app.js budget (enforced by `TestAppJSSizeBudget`) still holds (~139 lines
  after the change).
- Local-testing plumbing: `config.compose.yaml` sets
  `websearch_url: "${SEARXNG_URL}"` and the compose `dashboard` service
  passes `SEARXNG_URL` through from the host environment (unset → empty),
  so `./build.sh up` exercises both paths.
- No new Go dependencies; `go.mod` unchanged.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `config`: new optional `websearch_url` key (empty/unset valid, http/https
  validation when set); the example-config requirement changes to include
  the one approved deviation line.
- `links-bookmarks`: the Search requirement changes — the web-search
  fallback uses the configured URL (rendered as `data-websearch` on the
  search input) instead of the hardcoded Google template, and does nothing
  when unset.

## Impact

- Changed files: `internal/config/config.go` + `config_test.go`,
  `internal/links/links.go` + `links_test.go`,
  `web/templates/index.html`, `web/static/app.js`,
  `config.example.yaml`, `config.compose.yaml`, `compose.yaml`, `NOTES.md`.
- No dependency changes; no behavior removed (first-match Enter, "/" focus
  and local filtering stay as they are).