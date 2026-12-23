# Spec Delta

## ADDED Requirements

### Requirement: Undo window after marking a todo done

With JavaScript enabled, a todo marked done SHALL stay visible in the active
list, struck through and at its position, for 60 seconds, with a visible undo
control that marks it not done in one action. It SHALL then fade out and
move to the completed section. The done state SHALL be stored immediately,
not at the end of the window. The window SHALL survive page reloads in the
same browser tab and SHALL NOT apply to other tabs or devices.

#### Scenario: a done todo lingers

- **WHEN** the user marks a todo done
- **THEN** it is stored as done, and after the page reloads it is still in
  the active list at its position, struck through, with its undo control
  visible

#### Scenario: a misclick is undone

- **WHEN** the user activates the undo control within the window
- **THEN** the todo is stored as not done and stays in the active list as a
  normal todo

#### Scenario: the window survives a reload

- **WHEN** the page reloads within the window, for example because another
  todo was added
- **THEN** the done todo is still in the active list, and its window ends
  60 seconds after it was marked done, not after the reload

#### Scenario: the window ends

- **WHEN** 60 seconds have passed and the user is not interacting with the
  row
- **THEN** the row fades out over about a second and moves to its position
  in the completed section

#### Scenario: reduced motion

- **WHEN** the window ends and the user prefers reduced motion
- **THEN** the row moves to the completed section without animation

#### Scenario: interaction postpones the end

- **WHEN** the window ends while the row has pointer hover or keyboard
  focus, its edit form is open, or a todo is being dragged
- **THEN** the row stays until that interaction has ended

#### Scenario: marking done failed

- **WHEN** the done request fails and the todo is not stored as done
- **THEN** the todo stays in the active list as a normal todo and does not
  fade out

#### Scenario: without JavaScript

- **WHEN** a todo is marked done with JavaScript disabled
- **THEN** it appears only in the completed section after the reload

## MODIFIED Requirements

### Requirement: Completed todos are hidden by default

The panel SHALL render completed todos in a separate section that is hidden
by default, behind a "Show completed" disclosure carrying the completed
count and needing no JavaScript to open. The disclosure SHALL be the only
reveal path, except that a todo in its undo window is shown in the active
list: turning edit mode on or off SHALL NOT change the completed
section's visibility (all per-item controls work outside edit mode, so the
old "edit mode reveals completed todos" behaviour is retired). The
shown/hidden state SHALL reset on every page load. The count SHALL cover
every todo stored as done, including those in their undo window.

#### Scenario: completed todos are hidden by default

- **WHEN** the panel renders with completed todos present, none of them in
  its undo window
- **THEN** the main list shows only the not-completed todos and the
  completed section is hidden behind the disclosure with its count

#### Scenario: the disclosure reveals completed todos

- **WHEN** the user activates the "Show completed" disclosure
- **THEN** the completed todos become visible, rendered muted /
  struck-through, with their full controls (done toggle, edit, delete,
  drag handle) available without edit mode

#### Scenario: edit mode does not reveal completed todos

- **WHEN** the user turns edit mode on while the disclosure is closed
- **THEN** the completed todos stay hidden behind the disclosure

#### Scenario: the count includes todos in their undo window

- **WHEN** one todo was completed earlier and another is in its undo window
- **THEN** the disclosure's count is 2
