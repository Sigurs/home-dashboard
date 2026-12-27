# Spec Delta

## MODIFIED Requirements

### Requirement: Smoke checks against the running stack

`./build.sh smoke` SHALL start the compose stack (`up`), wait for
`http://localhost:8080/healthz` in a polling loop bounded by
`timeout 120`, run the five PLAN.md §10 checks against localhost with
plain curl and grep (no new dependencies), and then run `down` — `down`
SHALL run even when a check fails. Each check SHALL print `PASS` or `FAIL`
with a short label, and any `FAIL` SHALL make the command exit non-zero.
The checks are: (1) `/` returns 200 and contains the seeded short-link
titles; (2) the fragment endpoints `checks`, `electricity`,
`internet`, `wifi`, `devices`, `prs` all return 200 and the
electricity fragment contains `c/kWh`; (3) a same-origin `POST /bookmarks`
with the real form fields adds a bookmark, and the same POST with
`Origin: http://evil.example` returns 403; (4) `/api/export` is valid JSON
that includes the bookmark added in check 3; (5) `/about` lists
`github.com/jackc/pgx/v5`.

#### Scenario: the smoke run cleans up

- **WHEN** any of the five checks fails
- **THEN** `compose down` still runs before `./build.sh smoke` exits
- **AND** the exit code is non-zero

#### Scenario: the cross-origin check really sends the header

- **WHEN** check 3 sends the evil POST
- **THEN** the request carries `Origin: http://evil.example`
- **AND** the response status is 403
