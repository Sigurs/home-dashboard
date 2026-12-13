# Tasks: phase-02-config-store

## 1. Dependencies

- [x] 1.1 Add the code for the two dependencies, then `./build.sh tidy`; verify `go.mod`/`go.sum` contain exactly `github.com/jackc/pgx/v5` v5.13.0 and `go.yaml.in/yaml/v4` v4.0.0 (plus pgx's own transitive requires) and nothing else approved-outside.

## 2. Config

- [x] 2.1 `internal/config`: `Load(path)` — read YAML, expand with `os.ExpandEnv`, unmarshal, apply defaults (every key except `database_url`), validate: unknown check type, duplicate check name, bad duration, `cheap_below >= expensive_above`, empty `database_url` — each error names the offending key/name/value.
- [x] 2.2 `config.example.yaml` exactly per PLAN.md §9; `.env.example` with `DATABASE_URL=` and `MIKROTIK_PASSWORD=` placeholders only.
- [x] 2.3 Table-driven tests in `internal/config`: defaults applied from a minimal file; each §9 validation failure gives a clear error; `${VAR}` expansion works (set + unset); `config.example.yaml` parses with both env vars set.

## 3. Store and migrations

- [x] 3.1 `migrations/001_init.sql` with the §5 schema (shortlinks, bookmark_groups, bookmarks, check_results, wan_samples, electricity_prices, devices); root `migrations` package exposing the embedded files sorted by number (`go:embed`).
- [x] 3.2 `internal/store`: `Connect` (pgxpool + ping), `Migrate` (~40-line runner: creates `schema_migrations` if absent, applies each file whose number is higher than the stored version, each in its own transaction, inserts the version), `StartRetention` (hourly goroutine on the shared context; deletes check_results/wan_samples > 7 days, electricity_prices > 90 days; never deletes devices).
- [x] 3.3 Integration test in `internal/store` (skips without `DATABASE_URL`): create a throwaway database, migrate it (all §5 tables exist, version = 1), migrate again (no change, version unchanged), retention deletes only out-of-window rows and keeps devices; drop the database.

## 4. Server wire-up

- [x] 4.1 `internal/web`: `NewMux` takes a `Pinger`; `/healthz` → 200 when the ping succeeds, 503 otherwise; `LogRequests` middleware logging method, path, status, duration as JSON. Update the phase-1 handler tests (fake pinger for 200/503) and add a logging test.
- [x] 4.2 `cmd/dashboard/main.go`: `-config` flag (default `/config.yaml`), JSON slog default, load config, connect + migrate, start retention on the shared context, wire logging middleware, graceful shutdown closes the pool; `healthcheck` subcommand (load config, short-timeout connect, ping, exit 0/1).
- [x] 4.3 `config.compose.yaml`: `listen: ":8080"`, inline dummy `database_url` pointing at the `db` service, `timezone`.

## 5. Compose

- [x] 5.1 `compose.yaml`: `db` service (pinned postgres:18-alpine digest, `POSTGRES_PASSWORD: dashboard`, `pg_isready` healthcheck, named volume); `dashboard` mounts `./config.compose.yaml:/config.yaml:ro`, `depends_on` db healthy, healthcheck `["/dashboard","healthcheck"]`; `test` service back on the project network with `DATABASE_URL` pointing at `db` (phase-1 note resolved; record the choice in NOTES.md).

## 6. Acceptance criteria (PLAN.md §11 phase 2 check)

- [x] 6.1 `./build.sh lint` passes.
- [x] 6.2 `./build.sh test` passes, including the config table tests and the fresh-database migration-idempotency integration test.
- [x] 6.3 `./build.sh image` passes (image still under 30 MB).
- [x] 6.4 `./build.sh up` brings the stack up with the `db` service healthy, the dashboard compose healthcheck passes, and `GET http://localhost:8080/healthz` returns 200; then `./build.sh down`.
- [x] 6.5 `NOTES.md` updated: test-service networking choice, inline dummy password decision, `-listen` flag removal, any podman-compose quirks.