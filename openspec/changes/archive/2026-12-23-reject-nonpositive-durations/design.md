# Design

## Context

Motivation: see proposal.md. Durations are stored as text and parsed where they are used. Checks
reach the `checks` table in two ways: through `CreateCheck`/`UpdateCheck`, which validate, and
through `SeedChecks`, which inserts the config file's checks and relies on `config.validate()`.

This builds on the end state of `edit-stale-test-usability`: `store.PrepareCheck` holds the defaults
and `validateCheck`, and is used by create, update and `POST /api/checks/test`.

## Goals / Non-Goals

**Goals:** close every path by which a duration of zero or less reaches a ticker.

**Non-Goals:** a shared duration helper (three short comparisons do not need one); a new panel state.

## Decisions

### 1. Reject in `validateCheck`

After parsing, a value `<= 0` returns `ErrInvalidEntry` with
`interval "0s": must be greater than 0` (or `timeout …`). Through `PrepareCheck` this covers create,
update and the test route without further code. An empty field still gets its default first.

### 2. `runLoop` does not trust the stored row

For an interval or timeout `<= 0` it logs an error with the check's name, the field and the value,
and returns, as it does now for one that cannot be parsed. The reconciler keeps the check in its
running set, so the error is logged once per start or edit and not on every reconcile. Saving a
corrected check changes the definition, which starts it again; deleting it works as usual. Neither
the panel nor the edit and delete handlers parse the stored durations.

Rejected: recovering from panics in the goroutine (hides other bugs); replacing the value with the
default (runs something the owner did not enter); a migration (the owner can fix a row on the page).

**What the panel shows.** A check without results has the unknown mark and "—". A check that ran
before keeps its last result until retention removes it after 7 days, so it can look up although it
is not running; the uptime becomes "—" after 24 hours. This is already so for a stored duration that
cannot be parsed. Its edit form is pre-filled with the bad value; saving is rejected until it is
corrected or cleared (which gives the default).

### 3. The same rule in the config file

| Value | Where it goes | Rule |
| --- | --- | --- |
| check `interval` | seeded unvalidated into `checks`, then `runLoop`'s ticker | must be > 0 |
| check `timeout` | seeded unvalidated into `checks` | must be > 0 |
| `mikrotik.poll_interval` | `time.NewTicker` in `Poller.run`, also a goroutine without recover | must be > 0 |
| `electricity.windows` | `cheapestWindows`, which shows "—" for anything under one price slot | unchanged |

Decision 2 alone would stop the crash for seeded checks, but the config would then store a check
that never runs. `Poller.run` stays as it is: its interval comes only from the validated config.

## Risks / Trade-offs

- [The server refuses to start after the upgrade when the config file still has such a value, even
  if the stored check was corrected on the page] → The message names the check, field and value. The
  config files in the project folder have none.
- [A stored tcp check with the timeout `0s` ran without a limit and now stops running, while the
  panel shows its last result for up to 7 days] → Accepted: the log names it. Noted in `NOTES.md`.
- [A very small interval such as `1ns` is still accepted and keeps the server busy] → Accepted; no
  minimum was wanted.
