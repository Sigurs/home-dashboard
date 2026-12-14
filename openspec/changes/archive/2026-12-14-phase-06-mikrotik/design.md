# Design

## Context

Phase 2 loads and validates the `mikrotik` config (base_url, user,
password, insecure_skip_verify, ca_file, wan_interface, wifi_source,
poll_interval — the struct exists, nothing uses it yet) and the schema has
`wan_samples(sampled_at pk, rx_bps, tx_bps)` and
`devices(mac pk, hostname, first_seen, last_seen, acknowledged)`. Background
jobs follow the `checks.Start`/`electricity.Start` pattern: a goroutine on
the server's signal-derived context with one log line per cycle. The index
page lives in `internal/links` and renders `pageData` with `html/template`;
panels degrade instead of failing the page. The verified REST field reference
(`/tmp/opencode/mikrotik-rest-fields.md`) corrects PLAN.md's guessed field
names and wins where they disagree. Everything is stdlib-only in the pinned
container toolchain, and no committed file may contain wall-clock literals
(§0) — mockapi prices and counters are generated at runtime.

## Goals / Non-Goals

**Goals:**
- Read-only polling of the router (resource, health, WAN counters, public IP,
  registration table, DHCP leases) with correct traffic-rate maths, minute
  averages in `wan_samples`, and device upserts.
- The four §7 panels on the index, server-rendered, degrading to "router
  unreachable" instead of failing the page.
- `cmd/mockapi`: one fixture package serving both the compose test stack and
  the dashboard's tests (single source of truth), with rising counters and
  runtime-generated prices.
- `./build.sh image` builds both images; the compose `test` profile keeps
  working.

**Non-Goals:**
- No phase-7 features: no WAN area chart, no summary tiles, no
  `/fragment/<name>` live refresh — the chart slot stays a template comment.
- No new config keys; `config.example.yaml` untouched (byte-identical to the
  §9 example plus the owner-approved phase-05b line).
- No writes to the router: GET only, read-only API user assumed.

## Decisions

- **Client shape.** `mikrotik.NewClient(cfg.Mikrotik) (*Client, error)`
  builds an `http.Client` with a 5 s timeout and
  `CheckRedirect: http.ErrUseLastResponse` (the phase-4/5 pattern: no
  redirects followed at all). TLS: `insecure_skip_verify` true →
  `tls.Config{InsecureSkipVerify: true}`; else `ca_file` set → system cert
  pool plus the CA file; else default verification. The ca_file branch wins
  when both are set (an explicit CA is the more specific intent). Every
  request sets `Authorization: Basic …` (`req.SetBasicAuth`, stdlib base64);
  credentials are never logged. Response bodies are capped with
  `io.LimitReader` like the electricity fetcher.
- **Field parsing per the reference, not PLAN.md.** Memory values are raw
  byte-count strings ("687116288") parsed with `strconv.ParseInt` and
  rendered human-readable (GiB/MiB with one decimal). The health menu is a
  `{name,value,type}` list; the temperature entry is matched by
  `strings.Contains(lower(name), "temperature")` because the name varies by
  device — absent → the row is omitted. The public IP is the first
  `/rest/ip/address` entry's `address` with the CIDR prefix stripped.
  Interface counters accept both JSON numbers and numeric strings (defensive:
  REST answers strings, the reference shows numbers).
- **Registration-table mapping per `wifi_source`** (recorded per the task):
  - `wifi` → `/rest/interface/wifi/registration-table`: `signal` (dBm),
    `tx-rate`, `uptime`, `band`.
  - `wireless` → `/rest/interface/wireless/registration-table`:
    `signal-strength` (parsed defensively: a plain dBm value or a composite
    object — take its `strength`), `tx-rate` (string with unit, shown as-is),
    `uptime`; no band field → "—".
  - `capsman` → `/rest/caps-man/registration-table`: `rx-signal` (recorded
    choice: the reference lists `tx-signal`/`rx-signal`; rx-signal is the
    signal of the frames the client sends toward the AP), `tx-rate`,
    `uptime`; no band field → "—".
  - Unknown source → the poll fails with a clear logged error (config
  validation stays as it is; no new config keys).
- **Rate maths.** Each cycle keeps the previous counters and their time;
  `rx_bps = (rx - prevRx) × 8 / elapsed`. A counter that went DOWN (reset or
  reboot) skips the sample entirely: no row, no negative rate, and the last
  good rate is RETAINED in memory for the live display (recorded choice —
  simpler than a "stale rate" marker and matches §6 "keep the latest value").
  The first cycle only establishes the baseline (no rate yet → "—").
- **wan_samples bucketing** (recorded): the bucket key is
  `sampledAt.UTC().Truncate(time.Minute)`. Every cycle with a valid rate
  upserts the current minute's row as the RUNNING AVERAGE of the rates seen
  in that minute (sum/count kept in the poller under the same mutex). One
  row per minute, deterministic, and a test can assert the row's existence
  and shape without a controlled clock.
- **Device upsert.** Every lease MAC is upserted each cycle:
  `INSERT … ON CONFLICT (mac) DO UPDATE SET last_seen = EXCLUDED.last_seen,
  hostname = COALESCE(NULLIF(EXCLUDED.hostname,''), devices.hostname),
  address = COALESCE(NULLIF(EXCLUDED.address,''), devices.address)` —
  `acknowledged` and `first_seen` are never
  touched by an upsert (§6). MACs are normalised (trim + lowercase) before
  storage and lookup, so joins and the ack route are case-insensitive.
  New = `NOT acknowledged AND first_seen > now() - 7 days`.
- **`devices.address` via migration 002.** PLAN.md §5's schema has no
  address column but the new-devices panel shows one; a new migration
  (`002_device_address.sql`, `ALTER TABLE devices ADD COLUMN address text`)
  is the least invasive way — the runner already applies migrations by
  number.
- **Poller state and PanelData.** `mikrotik.Start(ctx, pool, cfg)
  *Poller` returns the poller (goroutine started inside, the established
  Start pattern). The poller guards its snapshot (last error, last ok,
  rates, resource snapshot, temperature, joined wifi rows, public IP) with a
  `sync.Mutex`. `mikrotik.PanelData(ctx, pool, poller)` takes the
  snapshot under the lock and queries only the new-devices list from the
  DB; display strings are precomputed (Mbit/s with one decimal, human
  memory, formatted uptime, relative first-seen) so the template stays dumb.
  An unreachable router is NOT an error for PanelData — it renders
  `Unreachable` with the remembered error text; only a DB failure returns an
  error, which the index handler degrades like the other panels.
- **`links.Register` grows a fourth parameter** `*mikrotik.Poller` (the
  phase-5 note: one signature that evolves per phase). The ack route
  `POST /api/devices/{mac}/ack` is registered there — the server struct
  already owns the pool and the CrossOriginProtection. Handler: validate the
  MAC against `^([0-9a-f]{2}:){5}[0-9a-f]{2}$` (400 otherwise), call
  `store.AckDevice` (404 when no row matched), else 303 redirect to `/`
  (PRG, no JS, app.js untouched).
- **Uptime formatting.** The raw RouterOS duration ("1d7h44m20s") is parsed
  into w/d/h/m/s components and rendered "1d 7h 44m" (seconds dropped when
  days are present, else "7h 44m 20s" / "44m 20s"); unparseable → the raw
  string. Pure function, tested.
- **Fixtures package.** `internal/mikrotik/fixtures` (a library, not
  `cmd/mockapi`, so both import it — `cmd` packages are not importable):
  `fixtures.Handler() http.Handler` serves all REST paths plus
  `/TodayAndDayForward`. WAN counters derive from `time.Since(start)` at
  fixed rates (rx 100 Mbit/s, tx 10 Mbit/s) so they rise between any two
  reads; cpu-load and free-memory vary gently with elapsed time. Prices are
  generated at request time: 96 slots from local midnight (Europe/Helsinki)
  today plus tomorrow, sinusoidal EUR/kWh values, RFC3339 `DateTime` strings
  with the real offsets — no committed wall-clock literals. Auth: `/rest/...`
  requires the PRESENCE of a Basic auth header (any credentials; 401 +
  `WWW-Authenticate` otherwise) — this proves the client sends the header
  while keeping the double credential-free; `/TodayAndDayForward` needs none.
  Query filters (`name`, `interface`) are accepted but not enforced (the
  double always answers with its one fixture interface) — recorded.
  Public IP is documentation-range (203.0.113.42, TEST-NET-3): no real
  addresses in fixtures.
- **mockapi auth credential choice** (recorded per the task): ANY
  credentials are accepted as long as the Basic header is present; the
  compose config uses the dummy pair `dashboard`/`dummy`. The double binds
  only inside the compose network (no published port).
- **Test placement.** Pure tests (rate maths, join/name/sort, uptime/memory/
  temperature parsing, MAC validation) run without a DB. Client/poller tests
  serve `fixtures.Handler()` from `httptest`. DB tests (wan_samples row,
  device upsert/new/ack flow, index render) use the throwaway-database +
  `requireDB` pattern. The "electricity endpoint parses with phase 5's
  fetcher" test lives in `internal/electricity` (it needs the unexported
  fetch path via the exported `FetchOne`, and the package already owns the
  DB test harness) and imports the fixtures package — test-only direction,
  no import cycle.
- **Unreachable test**: an `httptest` server is closed to get a definitely-
  dead port; the poller's cycle fails, the panel data reports
  `Unreachable` with the error text, and the index still renders 200.
- **compose/build**: `config.compose.yaml` gains the mikrotik block
  (`base_url: http://mockapi:8081`, dummy user/password, default
  wan_interface/wifi_source, `poll_interval: "5s"` so the local demo shows
  moving rates — recorded). The Dockerfile builds `./cmd/mockapi` in the
  build stage and adds a `mockapi` distroless stage (same pinned base,
  EXPOSE 8081). `build.sh image` builds both targets, tags
  `home-dashboard-mockapi:$(cat VERSION)` and size-checks both. The compose
  `mockapi` service gets the same hardening as `dashboard` and no published
  port; `dashboard` keeps waiting for `db` healthy (mockapi failures already
  degrade).

## Risks / Trade-offs

- The poller's in-memory snapshot means a restart briefly shows "—" rates
  until the first two cycles land (baseline + first delta). Accepted: §6
  only requires the latest value in memory.
- Running-average bucketing writes the same minute's row repeatedly (one
  upsert per cycle). Trivial load at a 10 s interval; the alternative
  (write only on minute change) would drop the last partial minute.
- mockapi ignoring query filters keeps the double small; a test that needs
  filtering behaviour would need to extend it, none does now.

## Migration Plan

Additive only: migration 002, new package, new service. Rolling back the
phase leaves an unused `devices.address` column — harmless.

## Open Questions

None — the open choices (reset behaviour, bucketing key, capsman signal
field, mockapi auth, compose poll interval) are recorded above and in
NOTES.md.
