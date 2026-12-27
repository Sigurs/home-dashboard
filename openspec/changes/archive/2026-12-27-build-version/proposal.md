# Proposal

## Why

The version has been `0.1.0` since the first build, so every published image overwrites the tag `0.1.0`, and the about page cannot tell which build is running. The owner asked for versions of the form `YYYY.MM.DD-SHORT_GIT_HASH-BUILD_NUMBER`, for the container too.

## What Changes

- CI gives every run its own version, for example `2026.12.28-0a1b2c3-57`: UTC date of the commit, 7 characters of its hash, number of the workflow run.
- That version is shown on the about page and is the image's tag on GHCR, next to `latest`. Earlier versions keep their tags; `0.1.0` stays as it is.
- **BREAKING** for scripts that read it: the `VERSION` file is removed. `build.sh` takes the version from the environment variable `VERSION`. Without it, the version and the local image tag are `dev`.
- The smoke test also checks that the about page shows the version that was built.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `build-pipeline`: where the version comes from, image tags, injection, smoke check 5, published tags; new requirement for the CI version.
- `about-licenses`: the shown version no longer comes from a file.

## Impact

- `VERSION` (deleted), `Dockerfile`, `build.sh`, `compose.yaml`, `.github/workflows/build.yml`, one comment in `internal/about/about.go`
- `docs/guide.md`, `PLAN.md`, `NOTES.md`
- No new dependencies or actions, no change to the workflow's permissions
- The gitops repository, in its own pull request, to use the new tag
