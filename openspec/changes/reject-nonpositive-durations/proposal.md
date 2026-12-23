# Proposal

## Why

A status check saved with the interval `0s` or a negative one stops the whole server: Go's ticker
panics on such an interval. The check is already stored by then, so the server stops again on every
restart. The config file has the same gap for its checks and for `mikrotik.poll_interval`. Found by
reading the code; the first tasks reproduce it.

## What Changes

- Creating, updating or testing a check with an interval or timeout of zero or less is rejected
  with a validation message.
- A stored check that already has such a value is not run, and an error is logged. The server and
  the other checks keep running, and the check can be corrected or deleted on the page.
- **BREAKING**: the server refuses to start when the config file has such a value for a check's
  `interval` or `timeout` or for `mikrotik.poll_interval`. An interval like that stopped the server
  anyway; a tcp check with `timeout: "0s"` (no limit) worked until now.

Out of scope: a minimum interval above zero, a database migration, `electricity.windows` (see
design.md), new dependencies.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `status-checks`: interval and timeout must be positive; a stored check that breaks this does not
  affect the rest.
- `config`: check durations and the router poll interval must be positive.

## Impact

- `internal/store/checks.go` (`validateCheck`), `internal/checks/checks.go` (`runLoop`),
  `internal/config/config.go` (`validate`), and their tests.
- `README.md` (config tables) and a `NOTES.md` entry.
- Implement after `fix-form-input-loss`, `todo-done-undo-window` and `edit-stale-test-usability`.
