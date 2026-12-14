# Tasks: phase-04-checks

## 1. Store queries (internal/store)

- [x] 1.1 `internal/store/checks.go`: `InsertCheckResult` (one row: check_name, checked_at, ok, latency_ms, detail, cert_expires_at), `LatestCheckResults` (DISTINCT ON per check, newest first) and `Uptime24h` (percent of ok rows per check over the last 24 h), plain functions over `*pgxpool.Pool`.

## 2. Checkers and scheduler (internal/checks)

- [x] 2.1 HTTP checker: one GET; healthy = 200–399 or `expect_status`; records latency; HTTPS records the certificate expiry from `resp.TLS`; per-check `tls_skip_verify`; `CheckRedirect` returns `http.ErrUseLastResponse` (no redirects followed).
- [x] 2.2 TCP checker (dial and close) and SSH checker (dial, read one line, healthy = starts with `SSH-`, never authenticates); both honour the per-check timeout via dialer timeout + read deadline.
- [x] 2.3 Pure `classify(ok, latency, certExpiry, now, slowThreshold)`: red when down, yellow when the certificate expires in under 14 days or latency is over the threshold, green otherwise; `SlowThreshold = 1000 ms` constant.
- [x] 2.4 `Start(ctx, pool, checks)`: one goroutine per check, run immediately then every interval, per-run `context.WithTimeout`, insert one `check_results` row and log one line per run (name, ok, latency, error); all stop when ctx is cancelled (retention-job pattern).
- [x] 2.5 `PanelData(ctx, pool, checks)`: grouped latest results + 24 h uptime % + dot classification + display strings (latency, uptime), unknown dot when a check has no results; leaves the panel ready for the phase-7 sparkline (template comment/data hook).

## 3. Wiring and page

- [x] 3.1 `cmd/dashboard/main.go`: start the scheduler after the retention job; pass `cfg.Checks` to `links.Register`.
- [x] 3.2 `internal/links`: `pageData` gains the checks panel; the index handler calls `checks.PanelData` and degrades to unknown dots on a query error (logged).
- [x] 3.3 `web/templates/index.html`: server-rendered status checks section (group headings, dot with `title` = error, name, latency, uptime %; sparkline deferred to phase 7); placeholder text no longer lists status checks.
- [x] 3.4 `web/static/app.css`: dot (up/down/warn/unknown) and check-list styles using only theme variables.
- [x] 3.5 `config.compose.yaml`: tcp check against `db:5432` and http check against the dashboard's own `/healthz` so `./build.sh up` stays healthy; `config.example.yaml` unchanged (exact §9 example).

## 4. Acceptance criteria (PLAN.md §11 phase 4 check)

- [x] 4.1 httptest server: 200 → up; 500 → down; slow handler (> threshold) → latency recorded and yellow; `expect_status` honoured.
- [x] 4.2 `httptest.NewTLSServer`: certificate expiry captured; self-signed reachable with `tls_skip_verify` and fails without; "expires in under 14 days → yellow" tested as a pure function with synthetic dates (offsets computed at runtime).
- [x] 4.3 TCP listener → up; closed port → down.
- [x] 4.4 Fake SSH banner listener (`SSH-2.0-test`) → up; garbage banner → down.
- [x] 4.5 Uptime % computed correctly from fixture `check_results` rows (real DB, skip without `DATABASE_URL`).
- [x] 4.6 Scheduler: each check in its own goroutine; cancelling the context stops them (short interval, real DB).
- [x] 4.7 `./build.sh lint` passes.
- [x] 4.8 `./build.sh test` passes.
- [x] 4.9 `./build.sh image` passes (image still under 30 MB).
- [x] 4.10 `./build.sh up`, `curl localhost:8080/` returns 200 with the checks panel present, then `./build.sh down`.
- [x] 4.11 `NOTES.md` updated: threshold location, redirect behaviour, compose checks choice, sparkline deferral.