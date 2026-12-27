# Design

## Context

- The Dockerfile, `build.sh` and the workflow each read the `VERSION` file.
- `./build.sh all` builds the dashboard twice: `image` builds the image that is scanned and published, and `smoke` builds `home-dashboard:local` through `compose.yaml`. Today the second build comes entirely from the cache, so smoke tests the binary that is published.
- The build stage gets no `.git` (`.dockerignore`), so the version has to come from outside.

## Goals / Non-Goals

**Goals:** a published image can be traced to its commit and run; smoke still tests the published binary.

**Non-Goals:** versions for local builds, release notes, git tags, cleaning up old images on GHCR, the gitops change.

## Decisions

- **The workflow computes the version once**, in a step right after checkout:

  ```bash
  date=$(TZ=UTC git show -s --date=format-local:%Y.%m.%d --format=%cd HEAD)
  echo "version=$date-${GITHUB_SHA::7}-$GITHUB_RUN_NUMBER" >> "$GITHUB_OUTPUT"
  ```

  `format-local` with `TZ=UTC` converts the committer date to UTC. The commit is in the checkout even though that is shallow. `GITHUB_SHA` and `GITHUB_RUN_NUMBER` are set by the runner, so nothing is interpolated into the script. `git rev-parse --short` was rejected: it may return more than 7 characters. The build clock was rejected: running a run again would give another version.

- **Steps get it through `env:`** as `VERSION`: the `./build.sh all` step and the save step. The job output `version` now reads the new step; the publish job stays as it is.

- **No `VERSION` file.** A committed file cannot contain its own commit's hash. `build.sh` sets `export VERSION=${VERSION:-dev}` once at the top and uses `$VERSION` in `image` and `scan`. Computing a version for local builds was rejected: uncommitted work would carry the hash of a commit it differs from, and every commit would leave another set of local tags.

- **`ARG VERSION=dev` directly before the two `go build` lines.** `go mod download`, `COPY` and `go generate` stay cached when only the version changes; the two compile steps run again. `build.sh image` passes `--build-arg "VERSION=$VERSION"` for `dashboard` and `mockapi`, which share the build stage. `snmpd` does not use it.

- **`compose.yaml` passes it too**: `args: {VERSION: "${VERSION:-dev}"}` for `dashboard` and `mockapi`. Without it, smoke in CI would compile and test a second binary with version `dev`, not the one that is published. `compose.deploy.yaml` and `tools/visual/compose.yaml` stay unchanged: they only make local images, which are `dev` by the Dockerfile's default.

- **Smoke check 5 also looks for the version** on the about page, with `grep -F` on `version <span class="nc-num">$VERSION</span>`. It is the only automatic check of the injection: the linker ignores a wrong `-X` path silently.

## Assumptions

- "Build number" is the run number of the build workflow. It counts pull request runs too, so published numbers have gaps.
- The date is UTC, so a merge shortly after midnight in Finland carries the previous day.
- In a pull request, CI builds GitHub's temporary merge commit, and the version names that commit. These images are never published.

## Risks / Trade-offs

- [Running a run again pushes the same tag again, possibly with another digest] → Same commit and version; gitops pins the digest.
- [Tags of one day do not sort by build, because the hash comes before the number] → Follows from the requested format. A tool that picks the newest tag must compare the date and the last number.
- [Someone has `VERSION` exported in their shell] → It becomes the local tag and is shown on the about page; harmless and visible.
- [`scan` needs the `VERSION` that `image` ran with] → `all` uses one value; by hand, set it for both or neither.

## Rollout

1. Merge. The first run on the default branch publishes the first new tag and moves `latest`. `0.1.0` is not touched again.
2. In a separate pull request, gitops pins the new tag and its digest.

Rollback: revert the commit; gitops can stay on any published tag.

The delta modifies "Publish the tested image to GHCR", which so far exists only in the change `publish-arm64-image`. That change has to be archived first.
