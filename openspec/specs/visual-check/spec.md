# visual-check Specification

## Purpose
A local command that shows how the page looks at the widths that matter, with mock data, and finds common layout
defects without manual work.

## Requirements

### Requirement: Screenshots of the page

`./build.sh visual` SHALL take screenshots in headless Chromium at 390, 1000, 1101 and 1440 px width, each in four
views: normal, edit mode, one open form, and with every live section marked as outdated. It SHALL write them to a
gitignored folder and replace the images of an earlier run. It SHALL NOT wait in real time for sections to become
outdated, and the app SHALL contain no code for this command.

#### Scenario: a run on an unchanged page

- **WHEN** `./build.sh visual` runs
- **THEN** the output folder has 16 images, one per width and view
- **AND** the command exits 0 and `git status` shows no change

#### Scenario: outdated sections

- **WHEN** the outdated view is captured
- **THEN** every live section shows its "last updated" note, within 10 seconds

### Requirement: Layout checks

The command SHALL check at every width that nothing scrolls sideways, that no panel title or "last updated" note
covers the text of another, that edit controls are not clipped or covered, and that the open form is inside the
window. It SHALL print one line per check and, after writing all images, exit non-zero if a check failed. A known
defect SHALL be listed by element and width and reported as known on every run, without failing. A listed defect
that no longer occurs SHALL fail the command.

#### Scenario: a layout defect

- **WHEN** a change clips an edit control, lets a note cover a title or makes a panel too wide
- **THEN** the check for it prints `FAIL` with the width and the element
- **AND** the images are written and the exit code is non-zero

#### Scenario: the known defect

- **WHEN** only the "Cheapest" table at 1101 px is too wide
- **THEN** the check prints `KNOWN` and the exit code is 0

### Requirement: Isolated temporary stack

The command SHALL use its own compose project, image tags and network with mock data only, publish no host port
and use no named volume. It SHALL remove its containers and network on every exit, also after a failure or an
interruption, and SHALL NOT change the containers, volumes or image tags of the local stack or the deployment.
The browser container SHALL run as non-root with any UID, read-only, without capabilities, container socket or
internet access.

#### Scenario: the local stack or the deployment is running

- **WHEN** `./build.sh visual` runs while another stack of the project uses host port 8080
- **THEN** the command works and the other stack's containers, volumes and image tags are unchanged

#### Scenario: an aborted run

- **WHEN** the command fails or is interrupted with Ctrl-C
- **THEN** no container or network of its compose project is left
