# Design

## Context

Phase 2 already loads and validates `checks` (`internal/config`: name, type,
target, group, interval, timeout, expect_status, tls_skip_verify; interval
defaults to 30 s and timeout to 5 s at load time) and the schema has
`check_results`. The index page lives in `internal/links` (phase 3) and
renders `pageData` with `html/template`. Background jobs follow the
`store.StartRetention` pattern: a goroutine sharing the server's
signal-derived context. Everything must run stdlib-only in the pinned
container toolchain.

## Goals / Non-Goals

**Goals:**
- Run the three configured check types on their own schedules and persist
  every result.
- Give the index page a grouped status panel with dots, latency and 24 h
  uptime, ready for the phase-7 sparkline.

**Non-Goals:**
- No latency sparkline (phase 7), no check editing in the UI (checks are
  config-only by design, §6), no new config keys beyond what phase 2
  already parses.

## Decisions

- **Slow threshold is a constant, not a config key.** §6 fixes the default
  at 1000 ms and `config.example.yaml` must stay exactly the §9 example
  (config spec), so a new `slow_threshold_ms` key would either change the
  example or be undocumented. `internal/checks` keeps
  `SlowThreshold = 1000 * time.Millisecond`; classification takes it as a
  parameter so tests can use a small value without sleeping.
- **Redirects: none followed at all.** The plan only forbids following
  redirects to *other hosts*; the simplest compliant option is a
  `CheckRedirect` that always returns `http.ErrUseLastResponse`. 3xx is
  already inside the healthy 200–399 range, so nothing is lost, and the
  checker never becomes a redirect follower by configuration accident.
- **Certificate expiry from `resp.TLS`.** After a successful HTTPS round
  trip, `http.Response.TLS.PeerCertificates[0].NotAfter` is the server
  certificate's expiry — no extra handshake.
- **Timeouts via context + deadlines.** The scheduler parses each check's
  timeout and passes it to `run`; each checker applies it itself. HTTP wraps
  the run context with `context.WithTimeout` (observed through the request
  context); TCP/SSH use `net.Dialer{Timeout}` plus `SetReadDeadline`,
  because a raw `net.Conn` does not observe context cancellation on its
  own.
- **SSH checker reads one line only.** `bufio.Reader.ReadString('\n')`
  after the dial; healthy means the line starts with `SSH-`. It never
  authenticates and never reads the rest of the handshake.
- **Store functions, not a repository.** `internal/store/checks.go` gets
  `InsertCheckResult`, `LatestCheckResults` (DISTINCT ON per check) and
  `Uptime24h` (count of ok / count, percent), matching the phase-2/3
  plain-functions-over-`*pgxpool.Pool` pattern. `checks.PanelData(ctx,
  pool, cfg.Checks)` composes them into grouped template data; the links
  handler calls it and degrades to unknown dots when the query fails
  (logged), so the rest of the page keeps working.
- **Dot classification is a pure function** `classify(ok, latency,
  certExpiry, now)` returning up/down/warn/unknown, tested with
  runtime-computed date offsets (no literal timestamps in committed
  fixtures, §0).
- **Checks with no results yet render an "unknown" (grey) dot.** Fresh
  start or a check whose first run has not landed; the panel lists every
  configured check regardless.
- **Local compose checks.** `config.compose.yaml` gets a tcp check against
  `db:5432` (up — proves the tcp checker and a green dot) and an http check
  against the dashboard's own `http://127.0.0.1:8080/healthz` (up after the
  first tick — proves the http checker, latency and expect_status). The
  mockapi does not exist until phase 6, so no check points at it. The
  example config keeps the §9 targets (NAS/router) untouched.

## Risks / Trade-offs

- A down check logs at Warn level every interval; at 30 s intervals that is
  fine for a home dashboard and is what §6 asks for (one line per run).
- `check_results` grows one row per check per interval; the phase-2
  retention job already prunes it after 7 days.
- The http self-check in compose fails its first run (the server may not be
  listening yet); the next tick fixes it. Accepted.