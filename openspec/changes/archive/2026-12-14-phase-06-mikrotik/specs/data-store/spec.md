# Spec Delta

## ADDED Requirements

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
