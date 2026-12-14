# Tasks: phase-06-mikrotik

## 1. Store and migration (internal/store, migrations)

- [x] 1.1 `migrations/002_device_address.sql`: `ALTER TABLE devices ADD COLUMN address text`.
- [x] 1.2 `internal/store/mikrotik.go`: `UpsertWanSample` (one row per minute bucket, `ON CONFLICT (sampled_at) DO UPDATE`), `UpsertDevice` (insert → first_seen+last_seen; conflict → last_seen, hostname when non-empty, address; never touched acknowledged/first_seen), `ListNewDevices` (unacknowledged, first_seen within 7 days), `AckDevice` (rows-affected so the handler can 404). MACs normalised (trim + lowercase) on the way in.

## 2. Fixtures package (internal/mikrotik/fixtures)

- [x] 2.1 `fixtures.Handler() http.Handler`: system resource (string values, raw byte-count memory), health list with a non-hardcoded temperature name (`board-temperature1`), interface counters rising with `time.Since(start)` (rx 100 Mbit/s, tx 10 Mbit/s), public IP in CIDR form (documentation range), the registration table in all three source shapes, DHCP leases (dynamic with `active-address`, one static with `address`, one with a comment, one host-name only, one without a registration entry). `/rest/...` requires a Basic auth header (any credentials, 401 otherwise); query filters accepted, not enforced.
- [x] 2.2 `/TodayAndDayForward`: prices generated at request time around today in Europe/Helsinki (96+96 fifteen-minute slots, RFC3339 with real offsets, sinusoidal EUR/kWh) — no committed wall-clock literals.
- [x] 2.3 Fixture tests: counters rise between two reads; the health/resource shapes match the field reference; the price endpoint answers the phase-5 shape.

## 3. REST client (internal/mikrotik)

- [x] 3.1 `client.go`: `NewClient` (Basic auth, 5 s timeout, `CheckRedirect: ErrUseLastResponse`, TLS per ca_file OR insecure_skip_verify, ca_file wins when both set), GET helper with body cap and status check, endpoint methods (resource, health, wan counters, address, registration table per source, dhcp leases) parsing per the field reference (numeric-or-string counters, CIDR strip, defensive signal-strength). Credentials never logged.
- [x] 3.2 Client tests against `fixtures.Handler()`: every endpoint parses; 401 without auth proves the header is sent; 3xx not followed; unreachable (closed port) errors.

## 4. Poller (internal/mikrotik)

- [x] 4.1 `poller.go`: `Start(ctx, pool, cfg) *Poller` (goroutine on the shared context, immediate then per `poll_interval`, checks/electricity pattern); one cycle fetches all six endpoints; rate from counter delta / elapsed, counter-down → skip sample and retain the last good rate; minute-bucket running average upserted into `wan_samples`; every lease MAC upserted into `devices`; snapshot (rates, resource, temperature, joined clients, public IP, last error) under a mutex; one log line per cycle (Info ok / Warn "router unreachable" with the error).
- [x] 4.2 Pure rate test: rising counters → correct Mbit/s; reset → skipped, last good rate retained.
- [x] 4.3 Poller tests against fixtures (httptest): two cycles produce a rate and a `wan_samples` row (minute bucket, positive rx/tx); device rows inserted with first_seen; unknown-MAC lease handling.
- [x] 4.4 Unreachable test: closed-port poller → snapshot reports unreachable with the error; `PanelData` renders it; the index still returns 200.

## 5. Panels (internal/mikrotik)

- [x] 5.1 `panel.go`: `PanelData(ctx, pool, poller)` — Internet (rx/tx Mbit/s one-decimal strings + public IP), wifi clients (join by MAC, name = comment > host-name > MAC, sorted, per-source signal/rate/uptime/band, count), health (model, version, formatted uptime, cpu-load, memory free/total human-readable, temperature row only when present), new devices (from the DB, first-seen relative to now, runtime-computed). Pure helpers: ROS uptime formatting, byte formatting, relative time, lease join, temperature match — each unit-tested (including the variable temperature name and raw byte-string memory).

## 6. Wiring (cmd, links)

- [x] 6.1 `cmd/mockapi/main.go`: `-addr` flag (default `:8081`), serves `fixtures.Handler()`.
- [x] 6.2 `cmd/dashboard/main.go`: `poller := mikrotik.Start(...)` next to `checks.Start`/`electricity.Start`; pass it to `links.Register`.
- [x] 6.3 `internal/links`: `Register` gains `*mikrotik.Poller`; `pageData` gains the mikrotik panel; the index handler degrades on error (logged) like the other panels; `POST /api/devices/{mac}/ack` wrapped in CrossOriginProtection — MAC format 400, unknown 404, success 303 PRG.
- [x] 6.4 Device-flow DB tests: first poll inserts with first_seen; new-device rule (unacknowledged + < 7 d); ack via the route (303, leaves the list); cross-origin POST → 403; unknown MAC → 404; bad format → 400.
- [x] 6.5 Electricity-endpoint test (internal/electricity): `FetchOne` against `fixtures.Handler()`'s `/TodayAndDayForward` stores generated slots — proves the compose stack end to end.

## 7. Page and theme

- [x] 7.1 `web/templates/index.html`: the four sections (internet with the phase-7 chart-slot comment, wifi table with count, health table, new-devices `<details>` with per-device ack forms); placeholder text drops "Internet, wifi and router…".
- [x] 7.2 `web/static/app.css`: styles for the four panels using only theme variables (TestTheme stays green).

## 8. Build, compose, docs

- [x] 8.1 `Dockerfile`: build `./cmd/mockapi` in the build stage; add the `mockapi` distroless stage (same pinned base, nonroot, EXPOSE 8081).
- [x] 8.2 `build.sh image`: build both targets, tag `home-dashboard-mockapi:$(cat VERSION)`, print both sizes, size-check both.
- [x] 8.3 `compose.yaml`: `mockapi` service (built from the target, no published port, hardened like `dashboard`); `config.compose.yaml`: mikrotik block pointing at `http://mockapi:8081` with dummy credentials, `poll_interval: "5s"`; the electricity URL unchanged; `config.example.yaml` untouched.
- [x] 8.4 `README.md`: start it with the MikroTik read-only-user section (the two RouterOS commands, marked "check against the docs", policy `read,api,rest-api`); note that phase 8 covers the rest.
- [x] 8.5 `NOTES.md`: Status entry, Decisions (every field-reference correction applied, bucketing key, reset-retention choice, mockapi auth, capsman signal field, compose poll interval, migration 002), "Owner must check by hand" entry for the real-router check (copy config.example.yaml → config.yaml, set mikrotik base_url/user, `set -a; . ./.env.local; set +a`, run) without revealing any value.

## 9. Phase check (PLAN.md §11 row 6) — acceptance criteria

- [x] 9.1 `./build.sh lint` green.
- [x] 9.2 `./build.sh test` green: rate maths incl. counter reset, lease join + name resolution + sort + count, new/acknowledge flow (insert, 7-day rule, 303, cross-origin 403, unknown 404), unreachable router (panels show the error, page 200), public IP + health parsing (raw byte-string memory, variable temperature name), mockapi electricity endpoint parses with the phase-5 fetcher + counters rise, wan_samples minute row shape.
- [x] 9.3 `./build.sh image` builds BOTH images under 30 MB.
- [x] 9.4 `./build.sh up` → `/` 200 with all four panels populated from mockapi, the electricity panel showing real generated data (no "No data."), the wifi table sorted, a curl same-origin ack works, `/healthz` 200 → `down` clean.
- [x] 9.5 app.js budget test still green (no JS added).
