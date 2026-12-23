# Tasks

Start only when `fix-form-input-loss`, `todo-done-undo-window` and `edit-stale-test-usability` are
implemented.

Never run `./build.sh up`, `down`, `smoke`, `all` or `deploy`: port 8080 is the user's running
deployment.

## 1. Stored checks cannot stop the server

- [x] 1.1 Add a scheduler test to `internal/checks/db_test.go`: store checks with the intervals `0s` and `-5s` and the timeouts `0s` and `-1s` (`store.SeedChecks` does not validate) next to a good one, and start the reconciler; the good check writes results, the others write none, and `PanelData` lists them as unknown with their stored values. Then, through the handlers, correct one, which starts running, and delete another, after which the good check still writes results. Verify with `./build.sh test` that it fails, with an interval case alone stopping the test run with the ticker panic
- [x] 1.2 Make `runLoop` log and return for an interval or timeout `<= 0` (design decision 2); verify that the test from 1.1 passes

## 2. New values are rejected

- [x] 2.1 Add `0s`, `0`, and negative intervals and timeouts to the bad cases in `internal/store/checks_test.go`, to the rejected forms in `internal/checks/web_test.go` with the message in the redirect, and to the test route's 400 cases with a target that must receive no connection; verify that they fail
- [x] 2.2 Add the rule to `validateCheck` and to its comment (decision 1); verify that the tests from 2.1 pass
- [x] 2.3 Correct any comment in `internal/checks/web.go` that calls a stored timeout of `0s` valid, and keep the test route's context limit; verify that a search for `0s` finds no such statement

## 3. Config file

- [x] 3.1 Add cases to `TestLoadValidation` for a check's `interval` and `timeout` and for `mikrotik.poll_interval`, each zero and negative; verify that they fail
- [x] 3.2 Add the rule to `validate()` in `internal/config/config.go` (decision 3), leaving `electricity.windows` alone; verify that the tests from 3.1 and `TestExampleConfig` pass
- [x] 3.3 State in the `README.md` config tables that the three values must be greater than 0, and add a dated `NOTES.md` entry with the cause, the rule and the tcp check with timeout `0s` that no longer runs; verify that neither has times of day

## 4. Final checks

- [x] 4.1 Run `./build.sh lint`, `./build.sh test`, `./build.sh image` and `./build.sh scan`; verify that each exits 0 and there is no CRITICAL or HIGH finding
- [x] 4.2 Run `openspec validate reject-nonpositive-durations --strict`; verify that it passes
