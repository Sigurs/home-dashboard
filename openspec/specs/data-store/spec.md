# data-store Specification

## Purpose
The Postgres store the dashboard persists to: the schema created by embedded
migrations at startup and the hourly retention job that keeps history inside
the limits from PLAN.md §2.

## Requirements

### Requirement: Schema migrations

The server SHALL embed its migration SQL files in the binary and, at startup,
apply every migration whose number is higher than the version stored in the
database, each in its own transaction, recording the applied version. The
first migration SHALL create the full schema from PLAN.md §5:
`schema_migrations`, `shortlinks`, `bookmark_groups`, `bookmarks`,
`check_results`, `wan_samples`, `electricity_prices` and `devices`.

#### Scenario: fresh database

- **WHEN** the server starts against an empty database
- **THEN** every table from PLAN.md §5 exists
- **AND** the stored schema version equals the highest migration number

#### Scenario: migration is idempotent

- **WHEN** migrations run a second time against an already-migrated database
- **THEN** no migration is applied again
- **AND** the stored schema version is unchanged

#### Scenario: failed migration rolls back

- **WHEN** a migration fails partway through
- **THEN** its transaction is rolled back and the stored version still
  reflects only successfully applied migrations

### Requirement: Hourly retention job

While the server runs, a retention job SHALL run hourly and delete rows older
than the PLAN.md §2 limits: `check_results` and `wan_samples` rows older than
7 days, and `electricity_prices` rows older than 90 days. The job SHALL NOT
delete from `devices` — `first_seen`/`last_seen` are the device history. The
job SHALL stop when the server's shared context is cancelled.

#### Scenario: old rows are removed

- **WHEN** the retention job runs with rows inside and outside each table's
  limit window
- **THEN** only the rows older than the limit are deleted

#### Scenario: devices are kept

- **WHEN** the retention job runs
- **THEN** no row in `devices` is deleted, whatever its `last_seen` value

### Requirement: Device address column

A migration after `001_init.sql` SHALL add an `address` column to `devices`,
so the new-devices panel can show the address a device's DHCP lease
currently holds. The migration SHALL apply on databases created by
`001_init.sql` as well as fresh ones, and the migration runner's
idempotency (version table) SHALL hold unchanged.

#### Scenario: existing and fresh databases gain the column

- **WHEN** the server starts against a database migrated by phase-2 code and
  against a fresh one
- **THEN** both end up with a `devices.address` column and a stored schema
  version of 2

### Requirement: Chart history queries

The store SHALL provide two read queries for the phase-7 charts, each a
single query whose rows the caller slices in Go (the `PricesBetween`
pattern):

- `WanSamplesSince(ctx, pool, since)`: the `wan_samples` rows with
  `sampled_at` at or after `since`, ordered by `sampled_at` ascending —
  the WAN 24 h area chart's data.
- `RecentCheckLatencies(ctx, pool, since, limit)`: for every check with a
  row at or after `since`, its most recent `limit` latencies (ms), ordered
  oldest first per check — the per-check latency sparklines' data. Checks
  without rows in the window are absent from the result.

#### Scenario: wan samples window

- **WHEN** `wan_samples` holds rows inside and outside the window
- **THEN** `WanSamplesSince` returns exactly the rows at or after `since`,
  oldest first

#### Scenario: recent latencies are capped per check

- **WHEN** a check has more rows in the window than `limit`
- **THEN** `RecentCheckLatencies` returns exactly the newest `limit`
  latencies for that check, oldest first, and checks without rows in the
  window are absent
