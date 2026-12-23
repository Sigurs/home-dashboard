# Spec Delta

## ADDED Requirements

### Requirement: Todo changes update only the panel

With JavaScript, adding, editing, deleting, completing and reopening a todo SHALL update the todo
panel from the server's stored state without loading the page again. The rest of the page SHALL stay
as it is, including scroll position, search text and edit mode, and an opened list of completed
todos SHALL stay open. A later page load SHALL NOT start in edit mode because of such a change.

#### Scenario: marking done keeps the page

- **WHEN** the user has scrolled down, typed a search text and opened the completed todos, and marks
  a todo done
- **THEN** the panel shows the todo as done and the new count, no page load happens, and scroll
  position, search text and the opened list are unchanged

#### Scenario: add, edit, undo and delete

- **WHEN** the user adds a todo, edits it, marks it done, undoes that and deletes it after confirming
- **THEN** the panel shows each stored result, in the same order as after a reload, without a page
  load

#### Scenario: declined delete

- **WHEN** the user declines the delete prompt
- **THEN** nothing is sent and the panel is unchanged

#### Scenario: reordering afterwards

- **WHEN** the user drags a todo after the panel was updated
- **THEN** the new order is stored, with one request

#### Scenario: edit mode

- **WHEN** the user changes a todo in edit mode and then reloads the page
- **THEN** edit mode stays on after the change and is off after the reload

#### Scenario: old error address

- **WHEN** the page shows an error from its address and a todo is then changed
- **THEN** the old error disappears and a reload does not show it again

#### Scenario: site data blocked

- **WHEN** the browser blocks site data and the user marks a todo done
- **THEN** the change is stored and the panel is updated without a page load

#### Scenario: without JavaScript

- **WHEN** a todo is changed with JavaScript disabled
- **THEN** the page reloads and shows the result

### Requirement: Panel updates keep unsaved input

An update of the todo panel SHALL NOT lose text typed in the quick-add row or the input of an open
edit form, except that of the change just stored.

#### Scenario: another todo is being edited

- **WHEN** a todo's edit form is open with unsaved changes and another todo is marked done
- **THEN** the form is still open with those changes, and saving it stores them

#### Scenario: quick-add row is filled in

- **WHEN** the quick-add row holds a title, a due date and a priority, and a todo is marked done
- **THEN** the row still holds all three

#### Scenario: typing on after an add

- **WHEN** the user changes the quick-add title while the todo just added is still being stored
- **THEN** the changed title is kept

### Requirement: Focus after a panel update

An update of the todo panel SHALL leave keyboard focus at a useful place: after an add in the empty
title field, after a keyboard action on a todo at the same control of that todo, and in the title
field if that todo is gone. Focus outside the panel SHALL NOT move. A mouse click on a todo's
control SHALL NOT leave focus in its row.

#### Scenario: several todos in a row

- **WHEN** the user types a title and presses Enter, then types another and presses Enter
- **THEN** both todos are stored without any click in between

#### Scenario: toggle by keyboard

- **WHEN** the user marks a todo done with the keyboard and presses the same key again a second later
- **THEN** the second press undoes it: the todo is stored as not done

#### Scenario: mouse click does not hold the undo window open

- **WHEN** the user marks a todo done with the mouse and moves the pointer off the row
- **THEN** the row leaves the active list when its undo window ends

#### Scenario: typing in the search box

- **WHEN** the user has moved to the search box before a todo change is answered
- **THEN** focus stays in the search box

### Requirement: Quick successive todo changes

Todo changes made in quick succession SHALL all be stored, and the panel SHALL NOT go back to an
older state, whatever the order or duration of the answers. A todo being dragged SHALL NOT be
disturbed by an update. The second click of a double click SHALL NOT revert a toggle.

#### Scenario: several todos marked done quickly

- **WHEN** the user marks three todos done in quick succession while the server answers slowly
- **THEN** all three are stored as done, each stays in the list for its undo window, and none shows
  as not done again after it was shown as done

#### Scenario: change during a drag

- **WHEN** a todo change is submitted while another todo is being dragged
- **THEN** the drag continues, and after the drop both the new order and the change are stored and
  shown

#### Scenario: double click

- **WHEN** the user double-clicks a todo's done control
- **THEN** the todo is done

### Requirement: Failed toggle or delete is shown at the todo

With JavaScript, when marking a todo done or not done, or deleting it, fails, the panel SHALL stay
as it was and the todo's row SHALL show the message as plain text, announced to assistive
technology. This applies to an error from the server, a failed connection, an unexpected response
and no answer within 10 seconds. The control SHALL be usable again.

#### Scenario: server cannot be reached

- **WHEN** the user marks a todo done and the connection fails
- **THEN** the todo stays not done, its row says that the change could not be confirmed, and
  a repeated click after the connection is back stores the change and removes the message

#### Scenario: failure among several changes

- **WHEN** two todos are marked done in quick succession and only the second request fails
- **THEN** the first is shown as done, and the second is shown as not done with the message in its
  row

## MODIFIED Requirements

### Requirement: Done toggle

Each todo SHALL carry a done state. In normal (non-edit) mode the server
SHALL accept a form POST that sets a todo's done state to an explicit
target value carried by the form, so marking a todo done or undone is a
single action that needs no JavaScript and no read-modify-write by the
client.

#### Scenario: marking a todo done

- **WHEN** a client submits the done toggle for a todo that is not done
- **THEN** the todo is stored as done and the panel shows it completed, with
  JavaScript without a page load and otherwise after a reload

#### Scenario: marking a todo undone

- **WHEN** a client submits the done toggle for a todo that is done
- **THEN** the todo is stored as not done

### Requirement: Undo window after marking a todo done

With JavaScript enabled, a todo marked done SHALL stay visible in the active
list, struck through and at its position, for 60 seconds, with a visible undo
control that marks it not done in one action. It SHALL then fade out and
move to the completed section. The done state SHALL be stored immediately,
not at the end of the window. The window SHALL survive page reloads in the
same browser tab and updates of the panel, and SHALL NOT apply to other tabs or devices.

#### Scenario: a done todo lingers

- **WHEN** the user marks a todo done
- **THEN** it is stored as done and is still in the active list at its
  position, struck through, with its undo control visible

#### Scenario: a misclick is undone

- **WHEN** the user activates the undo control within the window
- **THEN** the todo is stored as not done and stays in the active list as a
  normal todo

#### Scenario: the window survives a reload

- **WHEN** the page reloads within the window, for example because a
  bookmark was added
- **THEN** the done todo is still in the active list, and its window ends
  60 seconds after it was marked done, not after the reload

#### Scenario: the window survives an update of the panel

- **WHEN** another todo is added, changed or marked done within the window
- **THEN** the done todo is still in the active list, once, and its window
  ends 60 seconds after it was marked done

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

### Requirement: Rejected todo forms keep their input

With JavaScript, when the quick-add row or a todo's edit form fails, the form SHALL keep every
field as typed, an edit form SHALL stay open, and the error SHALL be shown as plain text inside
the form, announced to assistive technology. This applies to a validation error, a failed
connection and an unexpected response. A form SHALL NOT be sent again while a submission is in
progress.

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
