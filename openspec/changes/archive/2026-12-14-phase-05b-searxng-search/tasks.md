# Tasks: phase-05b-searxng-search

## 1. Config (internal/config)

- [x] 1.1 `Config` gains the field `WebSearchURL` (yaml key `websearch_url`; optional, no default: empty means "no web search").
- [x] 1.2 `validate()`: a non-empty `websearch_url` must parse and be http/https with a host (phase-3 `ValidateEntry` idea, minimal inline check); otherwise fail with a message naming the key and the value.
- [x] 1.3 Tests: valid value loads; omitted → ""; `websearch_url: "${SEARXNG_URL}"` end-to-end with the var set via `t.Setenv` and unset; `javascript:` (and another non-http scheme) rejected.
- [x] 1.4 `config.example.yaml`: add the one optional line `websearch_url: "${SEARXNG_URL}"` with a short comment (owner-approved deviation from the exact §9 example; recorded in NOTES.md).

## 2. Rendering (internal/links, web/templates)

- [x] 2.1 `pageData` gains `WebSearchURL`; the index handler fills it from `cfg.WebSearchURL`.
- [x] 2.2 `web/templates/index.html`: the search input carries `data-websearch="{{.WebSearchURL}}"` (empty attribute when unset; html/template escaping only).
- [x] 2.3 Test: index rendered with a configured URL carries `data-websearch="<url>"` on the search input; unset → empty attribute.

## 3. Client (web/static/app.js)

- [x] 3.1 Replace the hardcoded Google `SEARCH_URL` with the input's `data-websearch` value. Enter with no visible match: non-empty base → `window.open(base-without-trailing-slash + "/search?q=" + encodeURIComponent(query), "_blank", "noopener")`; empty → do nothing. First-match behaviour unchanged.
- [x] 3.2 `TestAppJSSizeBudget` still passes (file stays ≤ 150 lines).

## 4. Local testing plumbing

- [x] 4.1 `config.compose.yaml`: `websearch_url: "${SEARXNG_URL}"` with a short comment.
- [x] 4.2 `compose.yaml` dashboard service: `SEARXNG_URL: ${SEARXNG_URL:-}` environment passthrough (host env → container; unset → empty).

## 5. Acceptance criteria (phase-05b check, via ./build.sh)

- [x] 5.1 `./build.sh lint` green.
- [x] 5.2 `./build.sh test` green, including the new config and index-render tests and the app.js budget test.
- [x] 5.3 `./build.sh image` green (image still under 30 MB).
- [x] 5.4 `./build.sh up` with NO `SEARXNG_URL`: `/` returns 200 and the search input has no web-search target (empty `data-websearch`); then `SEARXNG_URL=http://127.0.0.1:9 ./build.sh up`: the attribute renders with that URL. Both observations recorded; `./build.sh down` clean.
- [x] 5.5 `NOTES.md` updated: key-name choice, noopener mechanism choice, the §9-example deviation, the verified `os.ExpandEnv` unset-var behaviour.