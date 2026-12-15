# Proposal

## Why

The owner wants the dashboard image available from the GitHub Container
Registry for an arm64 host, tagged with its version and `latest`. CI today
builds and tests on amd64 only, every image pin is a single-platform amd64
manifest digest that cannot run on arm64, and the publish job drafted on this
branch (commit 933bd63, PR #3) pushes only the `:VERSION` tag of an amd64
image. The spec does not yet record CI publishing at all.

## What Changes

- The CI `build` job runs on GitHub's native arm64 runner
  (`ubuntu-24.04-arm`) instead of `ubuntu-latest`, still running
  `./build.sh all` (lint, test, image, scan, smoke). The published image is
  the one that passed those checks. No QEMU, no multi-platform manifest:
  the published image is arm64 only.
- Local builds on the owner's x86_64 host stay native amd64; nothing changes
  in how `build.sh` is used there.
- The four pinned images (golang, distroless, postgres, trivy) are re-pinned
  from their amd64 manifest digests to their tags' multi-arch OCI index
  digests. Versions do not change: each index contains the currently pinned
  amd64 manifest byte for byte, so amd64 builds resolve to the same image and
  arm64 gains the matching image of the same version.
- The `publish` job drafted in PR #3 is recorded in the spec and extended: it
  pushes the tested image as `ghcr.io/<owner/repo>:<VERSION>` and, new,
  `:latest`. It runs only on pushes to the default branch, is the only job
  with `packages: write`, and runs no repository code.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `build-pipeline`: "Pinned, container-only toolchain" requires multi-arch
  index digests; "Hardened vulnerability scan" quotes the Trivy index digest;
  a new requirement covers native arm64 CI and publishing to GHCR with the
  `VERSION` and `latest` tags.

## Impact

- `.github/workflows/build.yml`: build job runner, publish job tags.
- Digest pins: `Dockerfile` (golang and both distroless `FROM`s), `build.sh`
  (`GOLANG_IMAGE`, `TRIVY_IMAGE`), `compose.yaml` (postgres, golang),
  `compose.deploy.yaml` (postgres), PLAN.md §3 table.
- Archived changes under `openspec/changes/archive/` and the history log
  `NOTES.md` are records and stay untouched.
- No new dependencies and no version changes. GHCR gains a
  `home-dashboard` package, which may start private.
