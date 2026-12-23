# todos Specification

## Purpose

The dashboard's todo list: todos with titles, optional due dates and
high/medium/low priorities, rendered as a panel with due-urgency colour
coding, a done toggle, form-based CRUD that works without JavaScript,
drag-reordering, and export/import support. All panel controls are
available outside edit mode.

## Requirements

### Requirement: Todo entry validation

The server SHALL accept a todo only when its title is 1–100 characters long
(counted in runes, after trimming whitespace), its priority is one of
`high`, `medium` or `low`, and its optional due date is a valid calendar
date in `YYYY-MM-DD` form. Any other input SHALL be rejected with a clear
error naming the problem, and no row SHALL be written. Rejection applies to
both form submissions and import. A todo has no URL field.

#### Scenario: over-long or empty title is rejected

- **WHEN** a client submits a todo with a title of 0 characters or more than
  100 characters
- **THEN** the server rejects it with an error and writes no row

#### Scenario: unknown priority is rejected

- **WHEN** a client submits a todo with a priority outside high/medium/low
- **THEN** the server rejects it with an error and writes no row

#### Scenario: malformed due date is rejected

- **WHEN** a client submits a todo whose due date does not parse as a
  `YYYY-MM-DD` calendar date
- **THEN** the server rejects it with an error and writes no row

#### Scenario: valid todo is stored

- **WHEN** a client submits a todo with a 1–100 character title, a known
  priority and an optional valid due date
- **THEN** the todo is stored and the client is redirected

### Requirement: Todo CRUD via plain forms

The server SHALL support creating, updating and deleting todos through
server-rendered HTML form POSTs, so creating, editing and deleting todos
works with JavaScript disabled. After a POST the server SHALL redirect
(303) back to the index, carrying a validation error in the query when the
change failed; database internals SHALL never be shown to the client.

#### Scenario: same-origin form POST changes data

- **WHEN** a same-origin client POSTs a valid todo form
- **THEN** the server applies the change and responds with a 303 redirect
  to the index

#### Scenario: invalid form submission shows an error

- **WHEN** a client POSTs a todo form that fails validation
- **THEN** the server redirects to the index with an error message naming
  the problem and writes no row

#### Scenario: todo works without JavaScript

- **WHEN** the index page is rendered with JavaScript disabled
- **THEN** adding, editing, deleting and completing todos is possible
  through the HTML forms alone

### Requirement: Todo controls are always visible outside edit mode

All todo controls — the add form, the per-row edit and delete controls, the
done toggle and the drag handles — SHALL be visible and usable with edit
mode off: the todos panel is self-contained and the global edit toggle SHALL
NOT change what the panel shows or hides (bookmarks, short links and groups
keep their own edit-mode-only controls).

#### Scenario: the add form is always visible

- **WHEN** the index page is rendered without edit mode on
- **THEN** the panel shows a compact quick-add row (title, optional due
  date, priority and an Add button) posting to the create-todo route

#### Scenario: per-item controls work without edit mode

- **WHEN** the index page is rendered without edit mode on
- **THEN** every todo row shows its drag handle, done toggle, edit control
  and delete control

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

### Requirement: Todo changes reject cross-origin requests

Every route that changes todo data — including the reorder endpoint —
SHALL reject a request whose Origin says it came from another site with
403, and SHALL change no data.

#### Scenario: cross-origin POST is rejected

- **WHEN** a client POSTs a todo change with an Origin header from another
  site
- **THEN** the server responds 403 and no data changes

### Requirement: Todo panel rendering and urgency colour coding

The index page SHALL render a todos panel listing every todo: title, due
date (when set), priority and done state. The due date SHALL be colour
coded by urgency with fixed thresholds: red when overdue or due today,
yellow when due within the next 3 days, green when due later, none when no
due date is set. Done todos SHALL render muted / struck-through. Priority
badges SHALL NOT reuse red, yellow or green. The panel SHALL show an
empty-state message when no todos exist.

#### Scenario: urgency colours follow the fixed thresholds

- **WHEN** the panel renders todos due today, due in 2 days, due in 10 days
  and without a due date
- **THEN** they render red, yellow, green and neutral respectively

#### Scenario: done todos are visually distinct

- **WHEN** the panel renders a done todo
- **THEN** it renders muted / struck-through rather than with its urgency
  colour

#### Scenario: empty panel

- **WHEN** no todos exist
- **THEN** the panel renders an empty-state message

### Requirement: Todo manual reordering

The server SHALL provide `POST /api/todos/order`, accepting JSON
`{"ids":[…]}` giving the new order, and SHALL rewrite the todos' `position`
values in a single transaction; a request naming an unknown id SHALL change
no position. The panel SHALL list todos in position order. Reordering by
drag-and-drop SHALL use the vendored SortableJS and requires JavaScript;
the drag handles SHALL be visible outside edit mode like every other todo
control.

#### Scenario: reorder is persisted

- **WHEN** `POST /api/todos/order` is sent with an ordered list of todo ids
- **THEN** the todos' positions match the order of `ids`, starting at 0

#### Scenario: reordering is atomic

- **WHEN** a reorder request names an id that does not exist
- **THEN** no position is changed

#### Scenario: drag handles are always visible

- **WHEN** the index page is rendered without edit mode on
- **THEN** the todo drag handles are visible and dragging reorders the
  list; turning edit mode on or off changes nothing about them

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

### Requirement: Todo schema migration

A migration after `002_device_address.sql` SHALL create a `todos` table
with an id, a title, an optional due date, a priority constrained to
high/medium/low, a done flag and a position column for the manual order,
and SHALL apply cleanly to databases created by the earlier migrations.
The retention job SHALL NOT delete from `todos`.

#### Scenario: fresh migration

- **WHEN** the server starts against a database at version 2 or lower
- **THEN** the `todos` table exists with the priority constraint and the
  stored schema version is 3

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
