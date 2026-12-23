# Design

## Context

Motivation: see proposal.md. This builds on the end state of `fix-form-input-loss`,
`todo-done-undo-window` and `edit-stale-test-usability`. The `fetch` submit listener in `app.js`
already follows the 303 and receives the full index page, then loads it a second time with
`location.replace("/")`. The done toggle and the deletes are submitted by the browser. The undo
window is set up once per page load. Search only filters `[data-search]`, which todos do not have.

## Goals / Non-Goals

**Goals:** reuse the page the server already sends; no server change.

**Non-Goals:** a general in-place update for the other panels; showing a change before the server
has confirmed it.

## Decisions

### 1. Replace the panel's content from the response

The submit listener also handles every form matching `.todos form`. It starts with
`if (ev.defaultPrevented) return`, so a declined delete prompt, handled by the listener before it,
sends nothing. `KEEP_INPUT` stays as it is for the other forms.

For a todo form, success (final URL without `error`, response OK) means: parse the text with
`DOMParser`, take its `section.todos`, put its children into the existing section with
`replaceChildren`, and then put the live elements of decision 2 in place of their new
counterparts. Not the other way round: Chromium computes the layout while live elements are taken
out, and the page then scrolls by the height of the quick-add row. `document.adoptNode` the new
section first, so that live elements never leave the document they belong to. A parsed page runs no scripts
and the text is the server's own escaped HTML, so this adds no injection risk; the CSP allows it.

Around the replacement, in one synchronous step so that the browser cannot paint or clamp the
scroll position in between:

1. `Sortable.get(list)?.destroy()` for the old lists.
2. Replace.
3. Place the rows in their undo window (decision 5).
4. Arm the new lists. The loop for the two todo lists moves out of `initSortables` into its own
   function, called on load and here.
5. Set the focus (decision 3).
6. Clean an old error address: remove `body > .nc-alert` and `history.replaceState(null, "", "/")`.
   A navigation to `/` did both until now.

`keepEditMode()` stays only on the path that still navigates. Todo forms are always prevented, so
the listener that covers browser-submitted forms skips them too, and no flag is left behind. Edit
mode itself is outside the section and simply stays.

Rejected: a `/fragment/todos` route (a server change that is not needed); changing rows in the
script before the answer (duplicates the server's rendering and ordering).

### 2. Carry live elements into the new content

These old elements take the place of their new counterparts:

| Element | Why |
|---|---|
| `.todo-add` | typed text, date, priority, error message, a send in progress |
| `#show-completed`, if both exist | its state |
| every `.item-edit[open]`, matched by the row's `data-id` | unsaved input, error message, a send in progress |

The edit popover that contains the form just saved is not carried, so it closes, unless its fields
were changed after it was sent. When a todo is
toggled, its own open popover is carried. A popover whose todo no longer exists is dropped.
Moving an input keeps its value.

After a successful add the quick-add row is `reset()`, but only if its fields still equal what was
sent (the comparison the check test already makes with `checkFields`). Otherwise the user has typed
on, and the text stays. Because this form survives, its `sending` marker must be cleared on success
too.

Rejected: delaying the update while anything is open or typed (a done todo would seem to ignore the
click); copying values field by field (more code, loses the error message).

### 3. Focus

Read `document.activeElement` before replacing. Always use `focus({ preventScroll: true })`.

- Outside the panel: leave it alone.
- After an add, if focus is in the quick-add row or nowhere: the title field.
- The element was carried over: focus it again, because moving it drops focus.
- Otherwise, only if it matched `:focus-visible` (keyboard use, or a text field): the same control
  of the same todo in the new content, found by the form's `action`. For a saved edit that is the
  todo's edit button. If the todo is gone, the title field.
- Otherwise, after a mouse click on a button: nothing, as after a reload.

The last case matters: a focused row postpones the end of the undo window, so focusing the undo
button after every mouse click would keep done todos in the list. After a keyboard toggle the row
does stay until focus moves on, which the undo requirement already says.

### 4. One request at a time

Todo requests go through one promise chain: each starts when the one before has been answered and
its content put in place. The form's fields are read at submit, not when its turn comes. Since every
answer is rendered after all earlier changes were stored, an older state can never replace a newer
one. Numbering requests and using only the latest answer is not enough: the server can handle two
parallel requests in either order. A failed request must not break the chain. Todo requests get
`AbortSignal.timeout(10000)`, so that a hanging one cannot block the rest for longer.

**Drag.** Reordering also changes the state, so:

- While todo requests are waiting or running, `<body>` has `data-busy`, and `app.css` gives all
  drag handles `pointer-events: none`. A drag cannot start then, normally for some milliseconds.
  All lists, because `Sortable.destroy()` also ends a drag that is running in another list.
  Not `aria-busy`: screen readers may hold back the error message inside such a region.
- If a drag is already in progress (`.sortable-chosen`), a request waits for its end, checking
  every 200 ms, before it is sent. SortableJS removes that class before it calls `onEnd`, in the
  same step.
- `onEnd` keeps the promise of its order request (with `.catch`, so a failed one does not fail
  later requests), and a todo request waits for it. `postOrder` gets the same 10-second timeout,
  because a hanging order request would otherwise block the chain. A refused order still
  reloads the page.

**Double click.** The new content arrives so fast that the second click of a double click would hit
the undo button in the same place, or in the completed list the todo that moved there. So a toggle
at the place of the last one (less than 20 px away, a row is higher) is ignored for 500 ms after
the content was put in place.

### 5. Undo window

- The entry is written when the done request has succeeded, just before replacing, not at submit:
  with several requests waiting, the first answer would drop the entries of todos not stored yet.
  The separate submit listener goes away.
- Placement becomes a function, called on load and after each replacement. It places each row that
  is in the completed list and starts its timer for the time left; other entries are dropped.
- Only the load drops expired entries. Later, an expired entry means that the row is still waiting
  (hovered, being edited) or fading, so it is placed again and `endUndo` decides anew. `endUndo`
  deletes the entry when it moves the row.
- Old timers: the one-second callback in `endUndo` returns if the row is not in the document
  (`isConnected`). That stops the timers of replaced rows; without it they would insert a second
  copy.
- Today, blocked site data ends the script at this block. The replacement now needs its variables,
  so reading and writing `sessionStorage` each get a `try/catch` and the entries live in memory.
  The undo window then works there too, until the page is loaded again.

### 6. Failures

The messages stay as they are. For add and edit they stay in the form. For the done toggle, undo and
delete the message goes at the end of the todo's row, on a line of its own: next to what was
clicked, naming the todo by its place, and moving nothing above it. `app.css` lets a row with a
message wrap (`.todo:has(> .nc-alert)`). A new attempt or the next update removes it.

An earlier answer may have replaced the row in the meantime. So if the form is no longer in the
document, look it up again by its `action`. If it is gone, so is the todo, and there is nothing to
report. Rejected: a message at the top of the panel, which shifts every row under the pointer.

An unconfirmed change may have been stored, as the message says; the next update shows it.

### 7. Line limit

`app.js` has 378 lines and the limit is 380. This change adds about 70, so the limit becomes at most
450. If the result is shorter, set the next multiple of ten.

## Risks / Trade-offs

- [The page stays open across an update of the server, so newer HTML meets an older script and
  style] → Accepted. The live sections already work this way. The forms still post to the server; a
  mismatch at worst loses an extra or shows "could not confirm" after a stored change, and one page
  load fixes it. Before this change a todo action happened to be that load.
- [Closing the tab at once after several quick clicks can lose those still waiting] → Accepted; each
  normally waits some milliseconds.
- [A timed-out request can still be stored later] → The next update shows it.
- [If a todo with an open edit form was completed in another tab, the form moves with it to the
  completed list, which may be closed] → Rare; the input is kept.
- [An update during the one-second fade starts the fade again] → Cosmetic.
