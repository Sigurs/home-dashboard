# Design

## Context

Phase 3 shipped the search box with a hardcoded Google fallback
(`SEARCH_URL = "https://www.google.com/search?q="` in `web/static/app.js`).
The owner requirement (NOTES.md) replaces it with the owner's SearXNG
instance, whose base URL comes from the `SEARXNG_URL` environment variable.
The config layer (phase 2) already expands `${VAR}` with `os.ExpandEnv`
before parsing, so an optional `websearch_url: "${SEARXNG_URL}"` key needs
no new mechanism: when the variable is unset, `os.ExpandEnv` replaces it
with the empty string (Go stdlib behaviour; `internal/config.Load` already
documents this and `TestLoadEnvExpansion` proves it for `DATABASE_URL`).
The index page is rendered by `internal/links` with `html/template`; the
search input lives in the top bar of `web/templates/index.html`. app.js is
budgeted at ~150 lines by `TestAppJSSizeBudget` (currently 134).

## Goals / Non-Goals

**Goals:**
- Enter with no local match opens `<base>/search?q=<query>` on the
  configured SearXNG base, in a new tab, with `noopener`.
- Unset/empty URL → Enter with no match does nothing (no third-party
  requests).
- A bad `websearch_url` (non-http/https) fails startup with a clear message.

**Non-Goals:**
- No change to first-match behaviour, "/" focus, or local filtering.
- No runtime UI for the URL; it is trusted config only.
- No `.env.local` handling in the repo (the owner's local file; never read).

## Decisions

- **Key name `websearch_url`** (top level, snake_case like `database_url`
  and `base_url`). Recorded in NOTES.md.
- **No default; empty means "no web search".** Validation only rejects a
  NON-empty value that does not parse as an absolute http/https URL with a
  host — mirroring phase 3's `store.ValidateEntry` idea, kept as a small
  inline check in `config.validate` (config must not import store; the
  message names the key and the value).
- **`os.ExpandEnv` unset-var behaviour verified, not assumed**: the Go
  documentation and the existing `Load` comment/test cover it, and the new
  tests drive `websearch_url: "${SEARXNG_URL}"` end to end with the var set
  (via `t.Setenv`) and unset.
- **Rendering**: `pageData` gains `WebSearchURL`; the template renders
  `data-websearch="{{.WebSearchURL}}"` on the search input — an empty
  attribute when unset. html/template does the attribute escaping; nothing
  is injected into a JS string literal.
- **New-tab mechanism: `window.open(url, "_blank", "noopener")`** (the
  feature-string form) rather than a synthesized `<a target=_blank
  rel=noopener>` click: one line, no DOM churn, and `noopener` is honoured
  by the feature string in all modern browsers. Recorded in NOTES.md.
- **Trailing slash tolerance**: app.js trims trailing "/" from the base
  before appending `/search?q=` so both `https://searx.example.com` and
  `https://searx.example.com/` work. The query is `encodeURIComponent`ed.
- **app.js budget**: the fallback replaces 3 lines with ~7 (plus a short
  comment); the file lands around 139 lines, under the 150 budget enforced
  by `TestAppJSSizeBudget`.
- **Local-testing plumbing**: `config.compose.yaml` sets
  `websearch_url: "${SEARXNG_URL}"` and the compose `dashboard` service
  passes `SEARXNG_URL: ${SEARXNG_URL:-}` through from the host environment
  (compose interpolates at parse time; unset → empty). This lets
  `./build.sh up` demonstrate both paths: no env → empty attribute;
  `SEARXNG_URL=http://127.0.0.1:9` exported → the attribute renders. No
  real host is ever contacted (the value is only rendered into the page;
  nothing on the server fetches it).
- **`config.example.yaml` deviation**: one optional line added
  (`websearch_url: "${SEARXNG_URL}"` with a short comment), owner-approved;
  recorded in NOTES.md and the proposal. `TestExampleConfig` still passes
  with only `DATABASE_URL`/`MIKROTIK_PASSWORD` set — the unset `SEARXNG_URL`
  expands to "", which is valid.