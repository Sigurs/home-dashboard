# Spec Delta

## ADDED Requirements

### Requirement: Rejected check forms keep their input

With JavaScript, when adding or editing a check fails, the form SHALL stay open with every field
as typed, including selections and checkboxes, and SHALL show the error as plain text inside the
form, announced to assistive technology. This applies to a validation error, a failed connection
and an unexpected response. A form SHALL NOT be sent again while a submission is in progress.

#### Scenario: http target without a scheme can be corrected

- **WHEN** the owner submits the add form with type http and the target `172.20.1.1:80`
- **THEN** nothing is stored, and the form stays open with all values and shows the validation
  error
- **AND** after the target is changed to `http://172.20.1.1:80`, submitting again stores the check

#### Scenario: rejected edit keeps the typed values

- **WHEN** the owner changes several fields of a stored check, one of them invalid, and saves
- **THEN** the form shows the error and the typed values, and the stored check is unchanged

#### Scenario: server cannot be reached

- **WHEN** the owner submits a check form and the connection fails
- **THEN** the form says that the change could not be confirmed and keeps the input
