# Design

## Context

Motivation: see proposal.md. This builds on the end state of `fix-form-input-loss` (add and edit
forms are sent with `fetch`, always call `preventDefault`, and end in `location.replace("/")` on
success only) and `todo-done-undo-window` (a last block in `app.js` that uses `sessionStorage`).
Other forms (delete, import, done toggle, acknowledge) are submitted by the browser. The checks
section is replaced by every refresh, except in edit mode.

## Goals / Non-Goals

**Goals:** small additions to the existing script, handler and template patterns.

**Non-Goals:** a shared framework for status messages; hiding results of saved checks; making the
probe code itself stricter.

## Decisions

### 1. One-shot flag for edit mode

- `keepEditMode()` sets `sessionStorage["keep-edit"]` if `#edit-toggle` is checked. It has its own
  `try/catch`, because access throws when site data is blocked: without it, a successful `fetch`
  save would land in the form's error path.
- It is called in two places: in the `fetch` submit listener right before `location.replace("/")`,
  and in a new `submit` listener, registered after the confirm and `fetch` listeners, when
  `!ev.defaultPrevented`. That covers the browser-submitted forms, and skips declined prompts and
  the `fetch` forms. So a rejected save sets nothing.
- On load the flag is removed, the checkbox is checked and `syncEditClass()` called. This goes near
  the end of the file, directly before the todo undo block, in its own `try/catch`. The page that
  `fetch` loads runs no script, so it cannot use up the flag.
- `#edit-toggle` gets `autocomplete="off"`. Browsers can restore a checkbox on reload, which would
  break "a reload starts with edit mode off".

Rejected: a URL parameter or fragment (survives reloads and bookmarks); permanent storage (an
ordinary visit would come up with the refresh paused).

### 2. Marking outdated sections

In the `[data-refresh]` loop, each element keeps `lastOk` (starts as `Date.now()`) and one
`<p class="stale-note">` that is not in the page yet.

- `fetch` gets `signal: AbortSignal.timeout(10000)`; it also covers reading the body. A non-OK
  response throws, so there is one failure path, the existing `catch`.
- Success: swap as today, set `lastOk`, remove the `stale` marker class. The swap itself removes
  the note, so notes cannot pile up or survive.
- Failure: if `Date.now() - lastOk >= Math.max(3 * interval, 60000)`, set the note's text with
  `Math.floor` minutes, append it (appending again does not duplicate it) and add the class.
  Three intervals mean at least two failures; the minute keeps the 10-second sections calm and
  makes N at least 1.
- Edit mode skips the whole attempt as today, so nothing is judged. If the first attempt afterwards
  fails, the section is really as old as the note says.

The class name must not be `stale`, which `app.css` uses for the electricity tag; use `is-stale`.

**Look.** `filter: grayscale(1)` on the section's children except the note: a green check is no
longer green. Calculated for every theme text colour on a panel over pure white, the contrast stays
at least 4.7:1. Darkening as well was rejected: at 90% brightness red text falls to 3.9:1; opacity
would also let the panel's border line show through the title. The rule applies only under
`body:not(.editing)`, because a filter would trap the popovers (fixed at the bottom on narrow
screens) and their stacking order inside the element.

**Place.** The note is positioned absolutely at the right end of the panel's top line, opposite the
title, like `.group-actions`, with the popover background, yellow text and small type. So nothing
moves. `.tiles` has no panel of its own: it gets `position: relative`. Above 800 px the main area
would clip a note above its edge, so while the tiles are marked the main area extends 0.6rem into
the gap above it (negative margin, equal padding). A note inside the tile's corner was tried first
and covered the last tile's value at 1000 px.

No live region: seven sections announcing every minute would be noise. The note is normal text.

### 3. Test route

`POST /api/checks/test` in `internal/checks/web.go`, next to the other JSON route and wrapped in
the same `CrossOriginProtection`. Steps:

1. `ParseForm` and `checkFromForm`. An empty name is replaced by a placeholder, so an unnamed check
   can be tested without a second set of validation rules.
2. `store.PrepareCheck(c) (Check, error)`: a new exported function holding the
   `withCheckDefaults` + `validateCheck` pair that `CreateCheck` and `UpdateCheck` both run now;
   both call it instead. Errors give 400 `{"error": …}`.
3. Take one of 4 slots without waiting (a buffered channel in `server`, used as a counting
   semaphore; the deferred receive frees it), else 429 `{"error": …}`.
4. Call the existing `run` with `min(timeout, maxTestTimeout)` and a context derived from
   `r.Context()` with `maxTestTimeout` (10 s; a package variable so that tests can shorten it, like
   `safetyReconcileInterval`). The context is needed as well: a stored timeout of `0s` is valid and
   means "no limit" to the TCP dialer.
5. Answer 200 `{"status", "latency_ms", "detail"}`, with the status from `classify`. If the check is
   down and its timeout was cut, the detail gets a suffix that tests stop after 10 s, because a
   saved check might still succeed. The probe's detail is cut to 200 characters first.

No reload signal, no store call besides the pure function. `run` does not touch SNMP; the metrics
are read by `runAndStore`, which is not used. An invalid SNMP host still gives 400, as saving would.

`checkSSH` ignores the context while it reads the banner. It then ends at its own read deadline, so
an SSH test takes at most 20 s and a closed browser does not end that part early. Accepted; the
slots bound it, and changing the shared probe code is not worth it.

**Logging.** Nothing new. The request middleware already logs one line with path, status and
duration, which is the project's one line per request. The target is left out on purpose: it can
belong to a check marked private.

### 4. Test button

- Both forms in `checks.html` get, before the submit button,
  `<button type="button" class="check-test">Test</button>` and an empty
  `<output class="check-result"></output>`. `type="button"` keeps Enter on Save; `output` is
  announced by screen readers and is not submitted.
- `app.css` hides the button unless `body.editing`, a class only the script sets. So it is hidden
  without JavaScript and needs no work after a refresh swap. The result shares the wrapping rule of
  `form > .nc-alert`.
- A delegated click listener sends the form's fields like the save does, ignores clicks while that
  form's test runs, shows "testing…", then `status · N ms · detail`, or the server's `error`, or a
  fixed message if there was no usable answer. It uses `textContent` only and a 30 s timeout. The result is
  scrolled into view, like the error of a rejected save, because the form can reach below the window.
- A delegated `input` listener clears the result, and an answer is dropped if the form's fields no
  longer equal what was sent. Otherwise "up" could stand under an address that was never tested.

### 5. Line budget

`app.js` had 236 lines; `fix-form-input-loss` adds about 40, `todo-done-undo-window` about 65 and
this change about 65 (15 edit mode, 15 outdated sections, 35 test), so about 405 was planned. The file has 378
lines, so the limit becomes **380**.

## Risks / Trade-offs

- [SSRF: anyone who can open the dashboard can make the server connect to an address of their
  choice and see the outcome] → Accepted. The app has no login, and a saved check already gives the
  same reach and shows the same detail. A test leaves no visible check behind, so limits apply:
  same-origin only, 10 s, 4 at a time, no redirects followed, no body returned. The detail can hold
  the HTTP status text, a dial or DNS error with addresses, or for ssh the first line the server
  sends, all as a saved check shows today. Blocking private addresses is no option: they are what
  the dashboard monitors.
- [If the page load after a browser-submitted form fails, the flag stays] → One later load in that
  tab starts in edit mode; harmless.
- [Edit mode staying on also keeps the refresh paused, so a new check shows no result until edit
  mode is off] → Accepted; the Test button gives the answer earlier.
- [A mark set before edit mode keeps its old number during edit mode] → Corrected by the next
  refresh.
- [After a computer wakes from sleep, a section can be marked until its next refresh] → True at that
  moment.
