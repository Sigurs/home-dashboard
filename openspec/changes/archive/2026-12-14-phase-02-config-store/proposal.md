# Proposal

## Why

Phase 2 of PLAN.md §11 row 2: "Config loading and validation. Store, migrations,
retention job". The server is currently hard-wired (static `/healthz`, no
database, no configuration). Every later phase needs three things that don't
exist yet: a validated configuration source (§6, §9), a Postgres store with
embedded migrations and a retention job (§5), and a health endpoint that
actually reflects the database (§6 cross-cutting).

## What Changes

- Add the two approved dependencies (PLAN.md §3) via `./build.sh tidy`:
  `github.com/jackc/pgx/v5` v5.13.0 and `go.yaml.in/yaml/v4` v4.0.0 — nothing else.
- New `internal/config`: load YAML, expand `${VAR}` with `os.ExpandEnv` (secrets
  only from env: `DATABASE_URL`, `MIKROTIK_PASSWORD`), apply defaults, and fail
  with a clear message on an unknown check type, a duplicate check name, a bad
  duration, or `cheap_below >= expensive_above`. Every key except
  `database_url` has a default (§9).
- Add `config.example.yaml` (exactly the §9 example) and `.env.example`
  (placeholder names only, no values).
- New `migrations/001_init.sql` with the §5 schema (`schema_migrations`,
  `shortlinks`, `bookmark_groups`, `bookmarks`, `check_results`,
  `wan_samples`, `electricity_prices`, `devices`), embedded with `go:embed`.
- New `internal/store`: `pgxpool` connection, a ~40-line migration runner
  (each file whose number is higher than the stored version, applied in its own
  transaction), and an hourly retention job that deletes rows older than the
  §2 limits (check_results and wan_samples 7 days, electricity_prices 90 days;
  devices are never deleted — first_seen/last_seen are history).
- Wire-up in `cmd/dashboard`: `-config` flag (default `/config.yaml`),
  migrations on startup, retention goroutine on the shared context, and a
  `healthcheck` subcommand (distroless has no curl) that pings the database.
- `slog` JSON logging: one line per request (method, path, status, duration)
  via middleware (§6 cross-cutting).
- `/healthz` returns 200 only when a database ping succeeds, 503 otherwise.
- `compose.yaml`: add the `db` service (postgres:18-alpine pinned by digest,
  dummy `POSTGRES_PASSWORD`, `pg_isready` healthcheck, named volume); add a
  compose healthcheck on `dashboard` running `["/dashboard","healthcheck"]`;
  mount `./config.compose.yaml:/config.yaml:ro` on `dashboard`; point the
  test-profile service's `DATABASE_URL` at `db` and resolve the phase-1
  networking note (return the test service to the project network, tolerating
  the cosmetic rootless netns message).

## Capabilities

### New Capabilities

- `config`: the configuration file — its keys, defaults, `${VAR}` environment
  expansion, and startup validation rules (§6, §9).
- `data-store`: the Postgres store — embedded migrations applied idempotently
  at startup and the hourly retention job with the §2 limits (§5).

### Modified Capabilities

- `dashboard-server`: the health endpoint changes from a static 200 to a
  database-ping gate (200/503), and the server gains per-request JSON logging.
- `build-pipeline`: compose gains the `db` service and a dashboard
  healthcheck; the test service gains a `DATABASE_URL` pointing at `db`; the
  dashboard service mounts a compose-local config.

## Impact

- New files: `internal/config/`, `internal/store/`, `migrations/`,
  `config.example.yaml`, `.env.example`, `config.compose.yaml`.
- Changed files: `go.mod`/`go.sum` (two dependencies), `cmd/dashboard/main.go`,
  `internal/web/` (healthz gate + logging middleware), `compose.yaml`,
  `Dockerfile` (comment only: dependencies now exist), `NOTES.md`.
- No behavior removed; the index page and static serving are untouched.