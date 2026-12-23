# Design

## Context

Motivation: see proposal.md. Every form handler answers a rejected change with a 303 to
`/?error=<message>` and a successful one with a 303 to `/` (`formRedirect` in `internal/links`,
`internal/checks` and `internal/todos`). The page must keep working without JavaScript, and the
CSP allows only same-origin scripts and requests.

## Goals / Non-Goals

**Goals:** keep typed input after any failed add or edit, with one piece of script for all forms
and no server change.

**Non-Goals:** keeping input without JavaScript; field-level error markers.

## Decisions

### 1. Submit add and edit forms with fetch and read the redirect

One delegated `submit` listener in `app.js` handles forms that match:

```
form.nc-form:not([data-confirm]), form.add-group, form.todo-add
```

| Part | Forms |
|---|---|
| `form.nc-form:not([data-confirm])` | short link, bookmark and check add and edit; group rename; todo edit (active and completed) |
| `form.add-group` | add group (inline, not a popover) |
| `form.todo-add` | todo quick-add (inline, not a popover) |

Not matched: deletes and import (`data-confirm`), the todo done toggle (`.todo-done`) and the
new-device acknowledge form. This is an allowlist, so a new kind of form keeps the plain browser
submit until someone adds it. A template test makes such an omission visible.

The listener prevents the default submit and POSTs `new URLSearchParams(new FormData(form))`; the
handlers use `ParseForm`, which does not read multipart bodies. `fetch` follows the 303. Then, in
this order:

1. The final `res.url` has an `error` parameter: show that message.
2. The response is not OK, or `fetch` threw: show a fixed message that the change could not be
   confirmed. It must not claim that nothing was saved, because the POST may have succeeded before
   the redirected page load failed.
3. Otherwise: `location.replace("/")`. Not `reload()`, because the current address may itself be
   an old `/?error=…`.

The message goes at the end of the form in a `<p class="nc-alert" role="alert">`, set with
`textContent` because it can quote user input. A new attempt removes the old message first. The
message must wrap inside the popover (which is as wide as its content), span both columns of the
check form, and take its own line in the two inline forms; that needs one small rule in `app.css`.

A marker on the form blocks a second submit while one is in flight and is cleared only on failure.
Disabling the button was rejected: it drops keyboard focus, and Firefox can restore the disabled
state after a reload.

Alternatives rejected:

- **Form values in the redirect URL:** puts private check names and targets into browser history
  and logs.
- **Render the index from the POST handler with the values:** much more code, across three
  packages.
- **Prepend `http://` silently:** guesses what the user meant.

### 2. No + in the top bar outside edit mode

The + label for `#edit-toggle` is removed: it only did what the pencil button does. The + in the
short-link list is `.edit-only`, so the top bar shows no + in normal mode and one in edit mode, with
and without JavaScript, and needs no script or style of its own.

Rejected after the owner tried it: keeping the label, hiding it in edit mode and opening the
add-short-link form on click. It was a second way to turn on edit mode.

The + buttons in each bookmark group and in the status checks panel stay: they add other things
and are not in the top bar.

### 3. Raise the `app.js` line budget to 300

`app.js` has 236 lines and `TestAppJSSizeBudget` allows 250, which this change exceeds. The limit
rises to 300, as it was raised before for other requested features. A second script file was
rejected: it would only sidestep the limit.

## Risks / Trade-offs

- [The script relies on the `?error=` redirect] → Handler tests pin both redirect targets.
- [A successful save loads the index twice, once by `fetch` and once by the browser] → Accepted;
  the page is small. `redirect: "manual"` hides the target address, so it is no alternative.
- [The error message quotes the rejected value and is in the redirect URL, so it can reach access
  logs] → Existing behaviour, unchanged. With JavaScript it no longer reaches browser history.
