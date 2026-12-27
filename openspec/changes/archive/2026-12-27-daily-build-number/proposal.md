# Proposal

## Why

The version ends with the workflow's all-time run number, which only grows and also counts pull request runs. The owner wants a daily build number: it is short and says which build of the day an image is.

## What Changes

- The last part of the version becomes the build's number within its UTC day, starting at 1: `2026.12.28-0a1b2c3-2` is the second build of that day.
- CI counts it from the git history, so its checkout fetches the full history.
- Unchanged: date and hash, `dev` for local builds, and tags that are already published.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `build-pipeline`: "CI build version" uses a daily build number instead of the run number.

## Impact

`.github/workflows/build.yml` (checkout and `version` step), `docs/guide.md`, `PLAN.md`, `NOTES.md`. No new permission, action or dependency.
