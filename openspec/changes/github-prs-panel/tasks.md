# Tasks

## 1. Verify the token

- [x] 1.1 Let the owner test a fine-grained token with a script that prints no token, titles or repository names, on a private repository with open pull requests and workflow runs; record the result in `NOTES.md` and revise the design accordingly

## 2. Configuration

- [x] 2.1 Add the `github` section with defaults and validation to `internal/config`; verify table tests cover every scenario of the `config` delta and that no error text contains the token
- [x] 2.2 Add the section to `config.example.yaml` and `config.deploy.yaml` (accounts `Sigurs`, `SigursAgent`) and pass `GITHUB_TOKEN` through in `compose.deploy.yaml`; verify the example-config test passes with the variable unset
- [ ] 2.3 Give the owner a command that adds the empty name `GITHUB_TOKEN` to `.env.example`, because the agent must not read `.env*` files; verify by the owner's confirmation
- [x] 2.4 Document in the README the four keys, how to create and renew the token, including the link that prefills GitHub's form for the real deployment (`https://github.com/settings/personal-access-tokens/new?name=home-dashboard&target_name=Sigurs&expires_in=90&pull_requests=read&actions=read&statuses=read`; confirm with the owner that it prefills correctly) and what to check before generating, `-e GITHUB_TOKEN` in the run command, who can see private titles, and which repositories are not covered; verify every key in `internal/config` appears there

## 3. Mock data

- [x] 3.1 Serve `POST /graphql`, `GET /repos/{owner}/{repo}/actions/runs` and `GET /repos/{owner}/{repo}/commits/{sha}/status` from `internal/mikrotik/fixtures` with entries for every status, a private repository, a bot, an HTML title and a duplicate between searches, all times relative to now; verify the fixture tests cover the Bearer requirement and that every status occurs
- [x] 3.2 Point `config.compose.yaml` at the mock API with a dummy token; verify `podman-compose config` succeeds

## 4. Client and status

- [x] 4.1 Write the status and check-state functions in `internal/github/status.go`; verify table tests cover each row of design Decision 4, each run result and commit status of Decision 3 (also `pending` with `total_count` 0), an unknown value for every GitHub field and every scenario of "Status meaning" and "Ready is never assumed"
- [x] 4.2 Write the client in `internal/github/client.go`; verify tests cover removing duplicates, the limits, link validation, an empty entry, a missing search, an oversized answer, a hanging server, a redirect whose target receives no request, 401, both kinds of rate limit, and one failing runs or commit status request affecting only its row

## 5. Poller and panel

- [x] 5.1 Write the poller with one log line per cycle (follow the `logging-best-practices` skill) and start it in `cmd/dashboard/main.go`; verify tests show that a failure keeps the last result, a rate limit pauses the requests, nothing is sent without a token or accounts, it stops with the context, and the log of successful and failed cycles contains no token, title or repository name
- [x] 5.2 Add the panel data, `web/templates/prs.html`, the section in `index.html` and the fragment `prs`; verify render tests cover each empty, missing, failed, incomplete and too-many state, an escaped HTML title, a private row whose labels do not contain the title, the order, and the absence of forms, and that the fragment tests include `prs`
- [x] 5.3 Style the panel in `web/static/app.css` with the theme's variables and place it in both grids; verify in Chromium in a container against `./build.sh up` at 1440, 1000 and 400 px: placement, scrolling with mouse and keyboard, reveal by click and key, the revealed state after a refresh, and links opening the right address; then run `./build.sh down`

## 6. Integration checks

- [x] 6.1 Add `prs` to the fragment list of the smoke check in `build.sh`; verify `./build.sh smoke` passes
- [x] 6.2 Run `./build.sh all` (lint, race tests, images, Trivy scan, smoke); verify it exits 0 and report any CRITICAL or HIGH finding with CVE, package, installed and fixed version
- [x] 6.3 Record decisions and accepted risks in `NOTES.md` and run `openspec validate github-prs-panel --strict`; verify it reports the change as valid

## Workflow follow-up

- After deployment the owner compares the panel with GitHub once, including a private repository.
- Archive the change after review and sync the deltas into the main specs.
