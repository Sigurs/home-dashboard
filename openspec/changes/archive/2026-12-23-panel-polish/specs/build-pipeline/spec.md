# Spec Delta

## MODIFIED Requirements

### Requirement: mockapi local test double

`compose.yaml` SHALL define a `mockapi` service built from the Dockerfile's
`mockapi` target, serving on port 8081 inside the project network only — no
published host port — hardened like the other services (read-only, non-root,
capabilities dropped, no-new-privileges). It SHALL serve the MikroTik REST
fixtures under `/rest/...` (interface
counters, address, the registration table, DHCP leases) requiring a Basic
auth header (any credentials), and the spot-price fixture at
`/TodayAndDayForward`. The fixture package SHALL be the single source of
truth for both the service and the dashboard's tests: the WAN byte counters
SHALL rise with elapsed time so traffic rates move between polls, and the
prices SHALL be generated around "today" in Europe/Helsinki at runtime —
never as literal committed timestamps (PLAN.md §0). `config.compose.yaml`
SHALL point the dashboard's `mikrotik.base_url` at `http://mockapi:8081`
with dummy credentials while the electricity URL stays
`http://mockapi:8081/TodayAndDayForward`.

#### Scenario: the stack serves fixture data end to end

- **WHEN** `./build.sh up` runs and the dashboard has polled at least once
- **THEN** `GET /` returns 200 with the router panels populated from
  mockapi and the electricity panel showing generated data

#### Scenario: counters rise between reads

- **WHEN** two requests to the mockapi interface endpoint are made some time
  apart
- **THEN** the reported byte counters are higher in the second response

#### Scenario: the test profile keeps working

- **WHEN** `./build.sh test` runs
- **THEN** the test service still compiles and runs `go test -race
  -count=1 ./...` with `DATABASE_URL` pointing at `db`, now including the
  mikrotik tests that serve the same fixture package from `httptest`

### Requirement: Smoke checks against the running stack

`./build.sh smoke` SHALL start the compose stack (`up`), wait for
`http://localhost:8080/healthz` in a polling loop bounded by
`timeout 120`, run the five PLAN.md §10 checks against localhost with
plain curl and grep (no new dependencies), and then run `down` — `down`
SHALL run even when a check fails. Each check SHALL print `PASS` or `FAIL`
with a short label, and any `FAIL` SHALL make the command exit non-zero.
The checks are: (1) `/` returns 200 and contains the seeded short-link
titles; (2) the fragment endpoints `tiles`, `checks`, `electricity`,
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
