# Design: phase-02-config-store

## Context

Phase 1 left a static server: `cmd/dashboard` parses `-listen` and runs
`internal/web.NewMux()` with `/healthz`, `/` and `/static/`. PLAN.md §11 row 2
adds config loading/validation (§6, §9), the Postgres store with migrations and
retention (§5), a DB-gated `/healthz` and request logging (§6 cross-cutting),
and the compose `db` service (§10). Constraints from §0/§3: containers only,
exactly two new dependencies at pinned versions, no timestamps in committed
files, no migration library.

## Goals / Non-Goals

**Goals:** a validated config with defaults and env expansion; an embedded,
idempotent migration runner and the §5 schema; an hourly retention job; a
`/healthz` that reflects the database; per-request JSON logging; a compose
stack with `db` that comes up healthy.

**Non-Goals:** any panel, check scheduler, electricity or MikroTik fetching
(phases 4–6); the `mockapi` service (phase 6); `go generate`/licenses
(phase 8). The store exposes only what this phase needs: connection,
migration, retention, ping.

## Decisions

- **Dependencies.** `./build.sh tidy` adds `github.com/jackc/pgx/v5` v5.13.0
  and `go.yaml.in/yaml/v4` v4.0.0 (exact §3 versions); `go.mod`/`go.sum` must
  contain nothing else. yaml/v4 keeps the yaml.v3 struct-tag API
  (`yaml:"…"`), so config structs are plain tagged structs.
- **Config package shape.** `config.Load(path)` reads the file, expands the
  whole raw text with `os.ExpandEnv` (the plan names this exact function; it
  expands every `${VAR}`, and the only vars the example uses are the two
  secrets), unmarshals into a `Config` struct, then applies defaults and
  validates. Defaults are applied by pre-filling the struct with a
  `defaults()` value before unmarshal, so absent keys keep defaults and
  present keys override them (the natural yaml.v3/v4 idiom). Errors are
  wrapped with the offending key/name/value; `database_url` empty is an error
  since it is the one key without a default.
- **Check entries** carry the §6 fields (`name`, `type`, `target`, `group`,
  optional `interval`, `timeout`, `expect_status`, `tls_skip_verify`); this
  phase parses and validates them (type ∈ http|tcp|ssh, unique name, valid
  durations) but does not run them (phase 4).
- **`-listen` flag is replaced by the config's `listen` key.** One source of
  truth; the flag was phase-1 scaffolding. Recorded as a deviation.
- **Migrations live in a root `migrations` package** (`migrations/migrations.go`
  with `//go:embed *.sql`), same precedent as the root `web` package:
  `go:embed` cannot reference `../..`. It exposes the migration files sorted
  by number; `internal/store.Migrate` runs them.
- **The runner owns `schema_migrations`** (PLAN.md §5 lists it in the schema,
  but the runner must read the stored version before any file runs): it does
  `CREATE TABLE IF NOT EXISTS schema_migrations (version int primary key)`,
  reads `max(version)` (0 if none), then for each file with number > stored
  version: `BEGIN; <file>; INSERT version; COMMIT`. ~40 lines, no library.
- **Retention** is `store.StartRetention(ctx, pool)`: a goroutine with a
  `time.Ticker` (1 h) that deletes `check_results`/`wan_samples` older than 7
  days and `electricity_prices` older than 90 days; it returns when `ctx` is
  cancelled (the shared shutdown context). `devices` is never touched. No
  first-run delay: startup already just migrated, and an immediate first pass
  is harmless.
- **`/healthz` gate.** `web.NewMux` takes a small `Pinger` interface
  (`Ping(ctx) error`) — the one abstraction needed so handler tests can fake a
  healthy/unhealthy database without a server; `*pgxpool.Pool` satisfies it.
  Handler pings with the request context: 200 on success, 503 otherwise.
- **Request logging** is `web.LogRequests(handler)` middleware wrapping the
  mux in `main`, logging method, path, status, duration with `slog` (JSON
  handler set as default in `main`). A tiny `responseRecorder` type captures
  the status code; duration measured around the inner call.
- **`healthcheck` subcommand.** `dashboard healthcheck` loads the same config
  (same `-config` flag), connects with a short timeout, pings, exits 0/1.
  Chosen over an HTTP self-request because the distroless image has no curl
  and no shell, and the plan names the DB ping as the health criterion.
- **compose `db`.** Pinned `postgres:18-alpine` digest,
  `POSTGRES_PASSWORD: dashboard`, `pg_isready -U postgres` healthcheck, named
  volume `db-data` at `/var/lib/postgresql` (the postgres 18 image's declared
  volume point; PGDATA lives under it). Dashboard `depends_on: db:
  condition: service_healthy` plus a compose healthcheck
  `test: ["CMD", "/dashboard", "healthcheck"]`.
- **Test-service networking (resolves the phase-1 note).** The test service
  goes back on the project network (no `network_mode: host`) with
  `DATABASE_URL=postgres://postgres:dashboard@db:5432/postgres?sslmode=disable`.
  The rootless netns "kill network process: permission denied" message on
  run/down is cosmetic (exit code stays 0) — tolerated and noted, per the
  phase-1 note's preferred fix.
- **`config.compose.yaml` inlines the dummy password**
  (`postgres://postgres:dashboard@db:5432/postgres?sslmode=disable`) instead
  of `${DATABASE_URL}`: §0 allows dummy inline credentials in compose-local
  files, and it keeps the dashboard service free of environment plumbing.
  It carries only `listen`, `database_url` and `timezone` for now; the
  mockapi-pointing keys arrive in phases 5–6 when those fetchers exist.
- **`.env.example`** lists `DATABASE_URL=` and `MIKROTIK_PASSWORD=` (names
  only, empty values, comment header) — no secret material anywhere.
- **Integration test freshness.** `internal/store` tests create a uniquely
  named throwaway database on the test server (`CREATE DATABASE`), migrate it,
  re-run migrations and assert the version is unchanged, then drop it — a
  genuinely fresh database per run regardless of the `db-data` volume state.
  Tests skip when `DATABASE_URL` is unset so plain `go test` stays usable.

## Risks / Trade-offs

- podman-compose may render the compose healthcheck or `depends_on`
  differently than docker compose → verified during the phase check with
  `./build.sh up`; any workaround recorded in NOTES.md.
- The postgres 18 image's data-directory layout changed in 18 → verified
  empirically (db comes up healthy and data persists across down/up).
- `os.ExpandEnv` expands more than the two secrets (any `${…}` in the file) →
  accepted: the plan names this function, and config files are trusted input.
- The `Pinger` interface is one method used once → kept because the handler
  tests need it; no other abstraction added.

## Migration Plan

Migrations run automatically at dashboard startup; nothing is deployed yet,
so rollback is `git revert` of the phase commit (orchestrator's job). The
`db-data` volume can be removed with `podman volume rm` if ever needed.

## Open Questions

- (none)