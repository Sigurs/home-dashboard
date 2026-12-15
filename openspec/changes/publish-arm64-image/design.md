# Design

## Context

See proposal.md - Why. Current state, observed on branch `ci/publish-ghcr`:

- `.github/workflows/build.yml` has one `build` job on `ubuntu-latest`
  running `./build.sh all` with `CONTAINER=docker` and a two-line
  `docker-compose` shim that maps onto the `docker compose` plugin. Commit
  933bd63 (PR #3) added a `publish` job and the hand-over steps: on
  default-branch pushes the build job `docker save`s `home-dashboard:<VERSION>`,
  uploads it with `actions/upload-artifact@v7` (retention 1 day) and exposes
  the version as a job output; `publish` downloads it with
  `actions/download-artifact@v8`, `docker load`s, tags
  `ghcr.io/${GITHUB_REPOSITORY,,}:<VERSION>`, logs in with `GITHUB_TOKEN`
  via `--password-stdin` and pushes that one tag.
- The Dockerfile's `dashboard` stage already carries
  `LABEL org.opencontainers.image.source="https://github.com/Sigurs/home-dashboard"`.
- All four image pins are single-platform amd64 manifest digests:
  Dockerfile (golang, distroless twice), `build.sh` (`GOLANG_IMAGE`,
  `TRIVY_IMAGE`), `compose.yaml` (postgres, golang), `compose.deploy.yaml`
  (postgres), PLAN.md §3 and the Trivy digest quoted in the build-pipeline
  spec. On an arm64 host these pins cannot run.
- PLAN.md §3 forbids upgrading, downgrading or swapping the approved
  images. The re-pin keeps every version; only the digest form changes.
- The dev host is x86_64 and runs the owner's local deployment from
  `compose.deploy.yaml`, built locally.

## Goals / Non-Goals

**Goals:**

- CI builds, tests, scans and smoke-tests the arm64 image it publishes.
- One set of pins that works on both the amd64 host and the arm64 runner,
  without changing what amd64 builds resolve to.

**Non-Goals:**

- An amd64 or multi-platform published image.
- Changing how the local deployment is built or run.
- Version bumps of any image or Go dependency.
- Signing, SBOM attestation or provenance for the published image.

## Decisions

### 1. Native arm64 runner instead of QEMU or buildx

The `build` job moves to `ubuntu-24.04-arm`, GitHub's standard arm64 Linux
runner for public repositories (there is no `-latest` arm64 alias). It runs
the unchanged `./build.sh all`, so the race-enabled tests, Trivy scan and
smoke checks all run against the arm64 binary and image that get published.

Alternatives: buildx with QEMU on `ubuntu-latest` would build arm64 but
test amd64 (or test under slow emulation), so the published image would not
be the tested one; a multi-platform manifest was not requested and would
need two builds per push.

### 2. Re-pin to multi-arch OCI index digests

Each pin becomes its tag's OCI index digest. A container engine resolving
an index picks the entry for the host platform, so the x86_64 host keeps
getting the exact amd64 manifest pinned today, and the arm64 runner gets
the arm64 manifest of the same tag. Checked against the registries:

| Image | Old (amd64 manifest) | New (index) | arm64 entry |
|---|---|---|---|
| `golang:1.27-trixie` | `sha256:6fe2543c0b54c17b8b2f76b53fa15c6b4136bcf5bbb2f3f142546d688ca39ae8` | `sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c` | `sha256:415670ab4a30986227548917c70397d4197aaed50dd7d0e79a2bb29803b1ac1d` |
| `gcr.io/distroless/static-debian13:nonroot` | `sha256:89e00a7e78df216bcbf495e7f43135f03ddbd3e98024a4104731872d6c8cf3c6` | `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` | `sha256:1bc76f0b74a48a40fc9856f2d412d6dded9c796c5bd36d7a3f4381f24b5f6bd3` |
| `postgres:18-alpine` | `sha256:21972f924ebcc8ab732377382b38f1c8e192ec060c4a6e52fe6f593ee9b52272` | `sha256:160c9d77c84f677c94b26bd4756374f9e5a482a2d225b727776e4d8ad864bf58` | `sha256:529fa6f100dd3362fc5b69b5202def03967083406037ab20033ad0748ac70d0a` |
| `aquasec/trivy:0.77.0` | `sha256:2549d88efbca87517ad102cbd43e741624b5ecd04cb86fa17798774f5a80844c` | `sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36` | `sha256:a4bff869dd4bc1594b33a0ace89c28b6ece891ace12dc150eadea325cbc16f4f` |

Each index lists the old amd64 digest as its `linux/amd64` entry, so this is
not a version change under PLAN.md §3. The PLAN.md §3 table records the new
index digests; NOTES.md and the archived changes keep the old digests as
history.

Alternatives: pinning per-architecture digests selected by a variable in
`build.sh` and the compose files would duplicate every pin and add branching
for no gain; leaving the amd64 pins would make the arm64 job fail.

### 3. Separate least-privilege publish job (kept from PR #3)

`build.sh` mounts the checkout, including the credentials
`actions/checkout` persists in `.git/config`, into containers that run
dependency code (Go modules, `go generate`, Trivy). The build job therefore
keeps the read-only token. Only `publish` holds `packages: write`, and it
runs no repository code: it downloads the saved image, loads, tags and
pushes it. The hand-over through an artifact guarantees the pushed image is
byte-for-byte the one that passed `./build.sh all`.

`publish` stays on `ubuntu-latest`: `docker load`, `tag` and `push` treat
the arm64 image as data and need no arm64 host.

### 4. Add the `latest` tag next to `<VERSION>`

`publish` tags the loaded image twice, `ghcr.io/<owner/repo>:<VERSION>` and
`ghcr.io/<owner/repo>:latest`, and pushes both. Both tags point to the same
manifest; the second push only uploads a tag.

### 5. Fork pull requests

The owner set the repository to require maintainer approval before workflow
runs from fork pull requests. The workflow stays on `pull_request` (read-only
token, no secrets for forks) and never uses `pull_request_target`.

## Risks / Trade-offs

- [The arm64 runner image may lack the `docker compose` plugin that the
  workflow's `docker-compose` shim relies on] → Verified only by the PR's CI
  run; if it is missing, install the plugin in a workflow step rather than
  changing `build.sh`.
- [`:<VERSION>` and `:latest` are overwritten on every default-branch push
  until `VERSION` is bumped] → Accepted; a pinned consumer should pull by
  digest. Bumping `VERSION` per release stays a manual owner step.
- [A new GHCR package may start private] → The owner may need to make the
  `home-dashboard` package public once after the first push.
- [The arm64 images of the four bases may carry different CVEs than the
  amd64 ones] → The CI scan runs on arm64 and fails on CRITICAL/HIGH, so a
  difference surfaces in the PR run; disposition per PLAN.md §11 row 9.
- [Index digests point to whatever the index listed when pinned; a registry
  re-push of the tag does not move them] → Intended: that is the point of
  pinning.

## Migration Plan

1. Re-pin and re-verify on the amd64 host (`./build.sh lint`, `test`,
   `image`): the resolved amd64 images are unchanged.
2. Switch the runner and add the `latest` tag in the workflow; push the
   branch and let this change's PR CI run on arm64.
3. After merge, confirm both tags on GHCR and, if needed, make the package
   public.

Rollback: revert the workflow change to return CI to `ubuntu-latest`; the
index pins keep working on amd64, so they need no rollback.
