# Spec Delta

## ADDED Requirements

### Requirement: Rejected todo forms keep their input

With JavaScript, when the quick-add row or a todo's edit form fails, the form SHALL keep every
field as typed, an edit form SHALL stay open, and the error SHALL be shown as plain text inside
the form, announced to assistive technology. This applies to a validation error, a failed
connection and an unexpected response. A form SHALL NOT be sent again while a submission is in
progress. The done toggle and the delete control are not affected.

#### Scenario: rejected quick-add can be corrected

- **WHEN** the user submits the quick-add row with a title of only spaces, a due date and a
  priority
- **THEN** the row keeps the due date and priority and shows the validation error
- **AND** after a title is entered, submitting again stores the todo

#### Scenario: rejected edit keeps the typed values

- **WHEN** the user edits a todo, changes its priority, enters a title of only spaces and saves
- **THEN** the edit form stays open with the changed priority and shows the validation error

#### Scenario: server cannot be reached

- **WHEN** the user submits a todo form and the connection fails
- **THEN** the form says that the change could not be confirmed and keeps the input
