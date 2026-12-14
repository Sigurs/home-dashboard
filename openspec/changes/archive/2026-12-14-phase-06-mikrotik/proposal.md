# Proposal

## Why

Phase 6 of PLAN.md §11 row 6: "MikroTik client, poller, mockapi, the four
panels, new devices". The config layer (phase 2) already loads and validates
the `mikrotik` settings and the schema already has `wan_samples` and
`devices`, but nothing talks to the router: there is no live WAN rate, no
public IP, no wifi client list, no router health and no new-device
acknowledgement. This phase delivers all four router panels plus the
`cmd/mockapi` test double that lets local testing exercise them (and the
phase-5 electricity fetcher) without ever touching the real router or
api.spot-hinta.fi (PLAN.md §2).

## What Changes

- New `internal/mikrotik` package:
  - **REST client**: Basic auth from config, TLS per `ca_file` OR
    `insecure_skip_verify` (default false), 5 s client timeout, read-only GETs
    only against the configured `base_url`, redirects never followed (the
    phase-4/5 `CheckRedirect` pattern). Field names follow the verified
    reference in `/tmp/opencode/mikrotik-rest-fields.md`, which corrects
    PLAN.md's guesses (raw byte-string memory values, dynamic DHCP leases use
    `active-address`, per-source wifi signal fields, variable health
    temperature name).
  - **Poller**: goroutine on the shared context at `poll_interval` (default
    10 s), the same `Start` pattern as `checks`/`electricity`. Each cycle
    fetches resource + health + WAN interface counters + public IP +
    registration table + DHCP leases; computes the traffic rate from the
    counter delta over elapsed time, SKIPPING the sample when a counter goes
    down (reset/reboot) and keeping the last good rate for the live display;
    writes one 1-minute average row into `wan_samples`; upserts every lease
    MAC into `devices` (insert → first_seen+last_seen; existing → last_seen +
    hostname, never clobbering `acknowledged`). One log line per cycle
    (ok/error); failures log a Warn "router unreachable" style detail. The
    last error is kept in memory for the panels.
  - **Four panels** rendered server-side on the index via
    `mikrotik.PanelData(ctx, pool, poller)` (mirrors the other panels;
    html/template only): Internet (current rx/tx in Mbit/s with one decimal +
    public IP; the 24 h area chart is phase 7 — the wan_samples rows are
    written now and the template keeps a chart slot comment), Wifi clients
    (registration entries joined to DHCP leases by MAC; name = lease comment,
    else host-name, else MAC; sorted by name; signal/rate/uptime/band where
    the configured `wifi_source` provides them; a count in the heading — the
    summary tile is phase 7), Router health (model, RouterOS version, uptime,
    cpu-load, memory free/total from raw byte strings, temperature when the
    health menu provides one), New devices (collapsible `<details>`;
    hostname, MAC, address, first seen relative to now; an acknowledge button
    per device = plain form POST to `/api/devices/{mac}/ack` wrapped in the
    existing CrossOriginProtection, PRG redirect, no JS).
  - **Router unreachable** degrades, never fails: the panels show "router
    unreachable" with the last error while the rest of the page keeps working
    (the phases 4/5 pattern).
- `devices` gains an `address` column via migration `002` (the new-devices
  panel shows the lease address; PLAN.md §5's initial schema has none).
- New `cmd/mockapi` + `internal/mikrotik/fixtures`: a fake MikroTik REST API
  and fake spot-hinta API serving ONE embedded fixture package that the tests
  serve from `httptest` too (single source of truth). Byte counters rise with
  elapsed time so rates move; prices are generated around "today" in
  Europe/Helsinki at runtime (no committed wall-clock literals); it accepts
  any Basic-auth credentials on `/rest/...` (401 without the header) — a
  local test double on the compose network, bound to nothing outside it.
- `compose.yaml` gains the `mockapi` service; `config.compose.yaml` points
  BOTH sources at `http://mockapi:8081` (the electricity URL stays as it is).
- `Dockerfile` gains the mockapi build + `mockapi` stage (§10);
  `./build.sh image` builds and size-checks both images.
- README.md starts (phase 8 covers the rest): the MikroTik read-only-user
  section with the two RouterOS commands, explicitly marked "check against
  the docs", noting the `read,api,rest-api` policy.
- The index placeholder text drops "Internet, wifi and router…".
- `config.example.yaml` stays byte-identical to the §9 example except the
  owner-approved phase-05b `websearch_url` line — untouched here.
- No new Go dependencies (§3): `net/http`, `encoding/json`, `crypto/tls`,
  `x509`, `sync`, `time`, `log/slog`, `regexp` only; `go.mod` unchanged.

## Capabilities

### New Capabilities

- `mikrotik`: the read-only REST client, the poller (traffic rate maths with
  counter-reset skip, wan_samples minute bucketing, device upsert,
  unreachable-state memory), the wifi lease join and name resolution, the
  new-device rule and the acknowledge endpoint, and the four
  server-rendered panels with their degradation behaviour.

### Modified Capabilities

- `dashboard-server`: the index page now includes the four router panels
  (§7); the placeholder text no longer promises them; the page keeps working
  (200, panels degrade to "router unreachable"/"unavailable") when the router
  or the database is down.
- `data-store`: a new migration adds `devices.address`; the store gains the
  wan_samples minute-average upsert and the devices upsert/new-list/ack
  queries.
- `build-pipeline`: the `mockapi` image target joins `./build.sh image`
  (both images built and size-checked) and `compose.yaml` gains the
  `mockapi` service the local stack points both data sources at.

## Impact

- New files: `internal/mikrotik/` (client, poller, panels, fixtures, tests),
  `internal/store/mikrotik.go`, `migrations/002_device_address.sql`,
  `cmd/mockapi/main.go`, `README.md`.
- Changed files: `cmd/dashboard/main.go` (start the poller, pass it to the
  links handlers), `internal/links/links.go` + `links_test.go` (Register
  signature, ack route, mikrotik panel in pageData),
  `web/templates/index.html` (four sections, placeholder drop),
  `web/static/app.css` (panel styles from the theme variables),
  `Dockerfile`, `build.sh`, `compose.yaml`, `config.compose.yaml`,
  `NOTES.md`.
- No dependency changes; no behaviour removed (`/healthz`, links, checks,
  electricity and retention stay as they are). The test profile keeps working.
