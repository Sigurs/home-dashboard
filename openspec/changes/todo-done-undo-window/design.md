# Design

## Context

The done toggle is a form POST to `/todos/{id}/done` with a 303 reload. The
row then renders in `ul.todos-completed`, which CSS hides until
`#show-completed` is checked. That row is already struck through and has a
working undo form, so it only needs to be shown in the other list for a while.

## Goals / Non-Goals

**Goals:** progressive enhancement in `app.js`, on top of unchanged server
behaviour.

**Non-Goals:** syncing the window between tabs or devices; an undo for
delete.

## Decisions

1. **State in `sessionStorage`.** On submit of `form.todo-done`, `done=true`
   stores the todo id with an expiry 60 seconds ahead; `done=false` removes
   it. Every form on the page reloads it, so in-memory state would be lost.
   On load, an entry that is expired or whose row is not in
   `ul.todos-completed` is dropped, which also covers a failed POST and a
   deleted todo.
2. **Move the rendered row.** On load, each remaining row moves into
   `ul.todos-list`, before the first row with a higher (position, id), the
   order `ListTodos` uses. This needs `data-position` on both row variants.
   The same insertion returns the row to `ul.todos-completed`.
3. **Fade by class and timer.** At expiry the row gets a class whose
   one-second opacity transition is defined only under
   `prefers-reduced-motion: no-preference`. A one-second `setTimeout`, not
   `transitionend`, then moves the row, so with reduced motion it simply
   moves. `night-city.css` has a reduced-motion rule, but it covers only
   `.nc::after`, so `app.css` needs its own.
4. **Postpone while busy.** The row is busy while it matches `:hover` or
   `:focus-within`, contains `.item-edit[open]`, or any todo row has
   SortableJS's `sortable-chosen` class (moving rows under a drag would
   disturb it). A busy row is rechecked every second. It is checked again
   when the fade ends; if busy, the class is removed and it waits again.
5. **Show the undo icon.** `app.css` hides the toggle's icon in
   `.todos-list` until hover or focus, so a lingering row would show an
   empty box. A rule for `.todos-list .todo.done` keeps the icon visible.
6. **Dragging includes the lingering row.** `idsIn(list)` then sends its id
   to `/api/todos/order`. `store.reorder` only writes `position` for the ids
   it gets and requires that they exist; it ignores the done state. So this
   is harmless, and better than excluding the id: an undone todo stays where
   the user saw it. The todo lists' `onEnd` also sets each row's
   `data-position` to its new index, as the server does, so a row returning
   later is placed correctly.
7. **Last block in `app.js`.** Reading `sessionStorage` throws when the
   browser blocks site data. At the end of the file that disables only this
   feature.
8. **Raise the `app.js` line budget.** `TestAppJSSizeBudget` allows 250 lines
   and the file has 236, so this change exceeds it. Raise the limit only as
   far as the result needs. The active change `fix-form-input-loss` raises it
   to 300 for its own code; whichever lands second must recount.

Rejected:

- A `done_at` column with a server-rendered grace period: raises migration
  and export questions for a purely visual nicety.
- Delaying the POST for a minute: the change is lost if the tab closes.

## Risks / Trade-offs

- [The disclosure count includes lingering rows] → Accepted; it matches what
  is stored.
- [Reordering one list numbers it from 0, so positions can repeat between
  the active and completed lists] → Existing behaviour. A lingering row may
  then sit a few places off; ties are broken by id, as on the server.
- [After a tap, touch browsers can keep `:hover` on a row] → The row stays
  until the next tap elsewhere or the next reload.
