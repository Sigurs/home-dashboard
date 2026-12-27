## ADDED Requirements

### Requirement: Layout defects fail the run

The command SHALL check at every width that nothing scrolls sideways, that no panel title or "last updated" note
covers the text of another, that edit controls are not clipped or covered, and that the open form is inside the
window. It SHALL print one line per check and, after writing all images, exit non-zero if a check failed.

#### Scenario: a layout defect

- **WHEN** a change clips an edit control, lets a note cover a title or makes a panel too wide
- **THEN** the check for it prints `FAIL` with the width and the element
- **AND** the images are written and the exit code is non-zero

## MODIFIED Requirements

### Requirement: Screenshots of the page

`./build.sh visual` SHALL take screenshots in headless Chromium at 390, 1000, 1279, 1280 and 1440 px width, each in
four views: normal, edit mode, one open form, and with every live section marked as outdated. It SHALL write them to a
gitignored folder and replace the images of an earlier run. It SHALL NOT wait in real time for sections to become
outdated, and the app SHALL contain no code for this command.

#### Scenario: a run on an unchanged page

- **WHEN** `./build.sh visual` runs
- **THEN** the output folder has 20 images, one per width and view
- **AND** the command exits 0 and `git status` shows no change

#### Scenario: outdated sections

- **WHEN** the outdated view is captured
- **THEN** every live section shows its "last updated" note, within 10 seconds

## REMOVED Requirements

### Requirement: Layout checks

**Reason**: The only known defect is fixed, so the list of known defects and its scenario go.
**Migration**: "Layout defects fail the run" keeps the four checks; every defect now fails the command.
