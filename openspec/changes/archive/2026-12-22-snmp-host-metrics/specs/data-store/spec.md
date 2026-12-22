# Spec Delta

## ADDED Requirements

### Requirement: Check metrics migration

A migration after `004_checks.sql` SHALL add to `checks` an SNMP switch,
off by default, and an SNMP host, empty by default, and nullable columns to `check_results` for the CPU, memory
and disk percentages, the disk details and the metrics failure reason. It SHALL
keep all existing rows, and the 7-day retention SHALL apply to the metrics
because they live in the same rows.

#### Scenario: existing database is upgraded

- **WHEN** the server starts against a database that already holds checks and
  results
- **THEN** all of them are kept, SNMP is off with an empty host on every
  check, and the old
  results have no metrics

#### Scenario: fresh database

- **WHEN** the server starts against an empty database
- **THEN** both tables have the new columns and the stored schema version
  equals the highest migration number
