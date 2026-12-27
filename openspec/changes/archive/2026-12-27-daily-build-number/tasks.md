# Tasks

## 1. CI

- [x] 1.1 `.github/workflows/build.yml`: set `fetch-depth: 0` on the checkout with a short comment why, replace the script of the `version` step with the one in design.md, and update the step's comment. Verify: the file parses (`python3 -I -c 'import yaml; yaml.safe_load(open(".github/workflows/build.yml"))'`), no `run:` contains `${{`, and the diff leaves the `publish` job and all `permissions` untouched.
- [x] 1.2 Run the script, taken from the YAML, with `bash -e` in a scratch repository outside the project, with `GITHUB_SHA` and `GITHUB_OUTPUT` set. The history has merges on two UTC days, one of a feature branch with several commits, and a commit just after midnight at `+0200`. Verify: the second build of a day ends with `-2`, the first of the next day with `-1`, the feature branch's commits are not counted, the `+0200` commit counts for the previous day, and a second run gives the same version.

## 2. Documentation

- [x] 2.1 Update the version example and its explanation in `docs/guide.md` (about page) and the format in `PLAN.md` §9; add a short entry to `NOTES.md` and leave the old one. Verify: `git grep -nE 'run.number|0a1b2c3-57' -- .github docs PLAN.md` finds nothing.

## 3. Final check

- [x] 3.1 Run `./build.sh lint` and `./build.sh test`. Verify: both pass.

## Workflow follow-up

- On the pull request, check that the CI run passes and `publish` is skipped.
- After the merge, check that GHCR has the tag with the daily number and that `latest` has the same digest.
