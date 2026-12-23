# Spec Delta

## ADDED Requirements

### Requirement: Rejected link forms keep their input

With JavaScript, when adding or editing a short link, bookmark or bookmark group fails, the form
SHALL stay open with every field as typed and SHALL show the error as plain text inside the form,
announced to assistive technology. This applies to a validation error, a failed connection and an
unexpected response. A form SHALL NOT be sent again while a submission is in progress. Without
JavaScript, the redirect with the error on the page SHALL remain.

#### Scenario: rejected short link can be corrected

- **WHEN** the user submits the add-short-link form with a title and the URL `172.20.1.1:80`
- **THEN** the form stays open with both values and shows the validation error
- **AND** after the URL is corrected, submitting again stores the link and shows it on the page

#### Scenario: rejected edit keeps the typed values

- **WHEN** the user edits a bookmark, enters a URL that is rejected and saves
- **THEN** the form shows the error and the typed values, not the stored ones

#### Scenario: server cannot be reached

- **WHEN** the user submits a link form and the connection fails
- **THEN** the form says that the change could not be confirmed and keeps the input

#### Scenario: rejected form without JavaScript

- **WHEN** a link form that fails validation is submitted with JavaScript disabled
- **THEN** the browser is redirected to the index page, which shows the error

## MODIFIED Requirements

### Requirement: Top bar and edit mode

The page SHALL render a top bar (PLAN.md §7) containing the short links, a
search box, an edit-mode toggle (pencil icon) and an about placeholder. The
edit-mode toggle SHALL show and hide the add/edit/delete controls and drag
handles. In edit mode the top bar SHALL also show exactly one add control,
which opens the add-short-link form; while edit mode is off it SHALL show no
add control. Reordering by drag-and-drop SHALL use the vendored
SortableJS. Creating, editing and deleting entries SHALL work without
JavaScript (plain form posts); search filtering and drag-and-drop require
JavaScript.

#### Scenario: edit toggle reveals controls

- **WHEN** the user turns on edit mode
- **THEN** the add/edit/delete controls and drag handles become visible
- **AND** with JavaScript disabled the form-based editing still works

#### Scenario: no add control outside edit mode

- **WHEN** edit mode is off
- **THEN** the top bar shows no add control, and the edit-mode toggle is
  visible

#### Scenario: one add control in edit mode

- **WHEN** the user turns on edit mode, with or without JavaScript
- **THEN** the top bar shows one add control and the add-short-link form is
  closed
- **AND** clicking that control opens the form
