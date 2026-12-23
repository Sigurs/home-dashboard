# Spec Delta

## MODIFIED Requirements

### Requirement: Edit mode survives a change

With JavaScript, when a form submitted in edit mode loads the page again, edit mode SHALL be on
after that load. This SHALL apply to one page load only: any other visit or reload SHALL start
with edit mode off. A cancelled submit, or a rejected one that stays on the page, SHALL NOT affect
a later page load. When the browser blocks site data, the change SHALL still be saved and edit
mode is off afterwards.

#### Scenario: several changes in a row

- **WHEN** edit mode is on and the user adds a bookmark, then edits a check, then deletes a short
  link
- **THEN** edit mode is on after each page load

#### Scenario: ordinary reload

- **WHEN** the user reloads the page after a change that kept edit mode on
- **THEN** the page starts with edit mode off and its sections refresh

#### Scenario: cancelled delete

- **WHEN** the user declines a delete prompt in edit mode and then reloads the page
- **THEN** the page starts with edit mode off

#### Scenario: rejected save

- **WHEN** a save in edit mode is rejected, the form stays open with its error, and the user then
  reloads the page
- **THEN** the page starts with edit mode off

#### Scenario: change outside edit mode

- **WHEN** the user acknowledges a new device while edit mode is off
- **THEN** edit mode is off after the page load

#### Scenario: site data blocked

- **WHEN** the browser blocks site data and the user saves a form in edit mode
- **THEN** the change is stored, the page loads with edit mode off, and search, refresh and
  reordering work
