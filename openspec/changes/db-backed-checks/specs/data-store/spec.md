# Spec Delta

## ADDED Requirements

### Requirement: Checks table migration

A migration after `003_todos.sql` SHALL create a `checks` table holding the
status-check definitions: `id` (primary key), `name` (unique, not null),
`type` (not null), `target` (not null), `group`, `interval`, `timeout`,
`expect_status`, `tls_skip_verify`, `private` and `position` (not null, the
manual drag order). The migration SHALL apply on databases created by
earlier migrations as well as fresh ones, and the migration runner's
idempotency (version table) SHALL hold unchanged.

#### Scenario: existing and fresh databases gain the table

- **WHEN** the server starts against a database migrated by pre-checks code
  and against a fresh one
- **THEN** both end up with a `checks` table and a stored schema version of
  4

### Requirement: Check definition queries

The store SHALL provide check-list queries in the plain-functions-over-the-
pool pattern: list ordered by `position` then `id`; create appending at the
end; update one definition; delete one check; reorder from an id order in
one transaction (unknown ids roll back); and seed inserting only names not
yet stored. Deleting SHALL NOT touch `check_results` rows.

#### Scenario: list returns the manual order

- **WHEN** checks exist with positions 2, 0 and 1
- **THEN** the list returns them in position order

#### Scenario: reorder is atomic

- **WHEN** a reorder request names an id that does not exist
- **THEN** no positions change and the error is reported as invalid

#### Scenario: seed inserts only missing names

- **WHEN** seeding runs with definitions where one name already exists
- **THEN** the missing names are inserted and the existing row is unchanged

#### Scenario: delete keeps history

- **WHEN** a check with `check_results` rows is deleted
- **THEN** the check row is gone and its result rows remain for the
  retention job