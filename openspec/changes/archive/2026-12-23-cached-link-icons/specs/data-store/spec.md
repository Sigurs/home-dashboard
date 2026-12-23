# Spec Delta

## ADDED Requirements

### Requirement: Link icons table

A migration after `005_check_metrics.sql` SHALL create a table for the stored link icons that holds,
per icon address, the image, its type, its content hash and the time of the last successful fetch.
All existing rows SHALL be kept. The export SHALL NOT contain stored icons.

#### Scenario: existing and fresh databases gain the table

- **WHEN** the server starts against a database with links from the previous version, and against an
  empty one
- **THEN** both have the table, the existing links are unchanged, and the stored schema version
  equals the highest migration number

#### Scenario: export stays the same

- **WHEN** a client exports the data before and after icons are stored
- **THEN** both exports are identical
