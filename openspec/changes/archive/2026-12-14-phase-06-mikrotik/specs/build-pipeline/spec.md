# Spec Delta

## MODIFIED Requirements

### Requirement: Image build and size budget

`./build.sh image` SHALL build BOTH the `dashboard` and the `mockapi`
targets of the Dockerfile, tag them `home-dashboard:$(cat VERSION)` and
`home-dashboard-mockapi:$(cat VERSION)`, print the image sizes, and fail if
the dashboard image is 30 MB or larger. The `mockapi` stage SHALL use the
same digest-pinned distroless base as the dashboard stage and run the mockapi
binary.

#### Scenario: image is within budget

- **WHEN** `./build.sh image` builds the dashboard image
- **THEN** the image size is printed
- **AND** the command succeeds only if the size is under 30 MB

#### Scenario: both images build

- **WHEN** `./build.sh image` runs
- **THEN** both the dashboard and the mockapi images are built and their
  sizes printed

## ADDED Requirements

### Requirement: mockapi local test double

`compose.yaml` SHALL define a `mockapi` service built from the Dockerfile's
`mockapi` target, serving on port 8081 inside the project network only — no
published host port — hardened like the other services (read-only, non-root,
capabilities dropped, no-new-privileges). It SHALL serve the MikroTik REST
fixtures under `/rest/...` (system resource, system health, interface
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
