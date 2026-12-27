# Spec Delta

## ADDED Requirements

### Requirement: Check count in the panel title

The title of the status checks panel SHALL show how many checks are up and how many there are, for
example "6/7 up". Every check that is not down SHALL count as up, an unknown one included. The count
SHALL be muted when no check is down and red otherwise. Without checks there SHALL be no count. It
SHALL be part of the checks fragment.

#### Scenario: no check is down

- **WHEN** the panel shows an up, a warning and an unknown check
- **THEN** the title shows "3/3 up" in the muted colour

#### Scenario: a check is down

- **WHEN** one of seven checks is down
- **THEN** the title shows "6/7 up" in red

#### Scenario: no checks

- **WHEN** no check is stored
- **THEN** the title shows no count

#### Scenario: a check goes down while the page is open

- **WHEN** a check goes down and the checks section is refreshed
- **THEN** the title shows the new count without a page load
