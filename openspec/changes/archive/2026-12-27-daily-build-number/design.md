# Design

## Context

The `version` step in `.github/workflows/build.yml` ends the version with `GITHUB_RUN_NUMBER`. GitHub has no daily run number. The checkout fetches a single commit.

## Goals / Non-Goals

**Goals:** a number that starts at 1 each UTC day and stays the same when a run is repeated.

**Non-Goals:** changing `build.sh`, the Dockerfile, `compose.yaml`, the `publish` job or published tags.

## Decisions

**Count commits, not runs.** The number is how many commits on the first-parent history of the built commit, itself included, have the same UTC committer date. One merge on the default branch is one commit there and one build.

```bash
export TZ=UTC
days=$(git log --first-parent --date=format-local:%Y.%m.%d --format=%cd)
date=${days%%$'\n'*}
count=$(grep -cxF "$date" <<<"$days")
echo "version=$date-${GITHUB_SHA::7}-$count" >> "$GITHUB_OUTPUT"
```

The first line of `days` is the built commit's date. The checkout needs `fetch-depth: 0`; with one commit the count would always be 1.

For the last 12 builds of the default branch this gives the same numbers as counting the real runs per day.

*Alternative:* counting runs through GitHub's API. It needs an extra permission or call, and the numbers change when runs are deleted.

## Risks / Trade-offs

- A direct push of several commits at once skips numbers → accepted; the numbers still grow within the day.
- A pull request run's version can have the same date and number as the next build → it is never published, and the hash differs.
- `2026.12.27-6d13105-40` stays published, so later builds of that day have lower numbers → only on the day of the switch.
