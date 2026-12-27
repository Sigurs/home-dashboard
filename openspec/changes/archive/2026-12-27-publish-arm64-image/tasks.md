# Tasks

## 1. Re-pin images to multi-arch index digests

- [x] 1.1 Re-verify each index from design.md Decision 2 against its registry before editing: fetch the index by digest with `curl` and `Accept: application/vnd.oci.image.index.v1+json` (Docker Hub images need an anonymous pull token from `auth.docker.io`; `gcr.io` needs none) and confirm its `linux/amd64` entry is the old pinned digest and its `linux/arm64` entry is the listed arm64 digest; stop and report if any differs.
- [x] 1.2 Replace the old digests with the index digests in `Dockerfile` (golang and both distroless `FROM`s), `build.sh` (`GOLANG_IMAGE`, `TRIVY_IMAGE`), `compose.yaml` (postgres, golang) and `compose.deploy.yaml` (postgres); verify with `git grep` that none of the four old digests remain outside `NOTES.md` and `openspec/changes/archive/`.
- [x] 1.3 Update the PLAN.md §3 table to the index digests, with a short note that they are multi-arch index digests of the same approved versions; verify by reading the table.
- [x] 1.4 On the amd64 host, run `./build.sh lint`, `./build.sh test` and `./build.sh image`; verify all pass, the dashboard image stays under 30 MiB, and `podman image inspect` of the pulled golang, distroless and postgres images shows the same image IDs as before the re-pin (the amd64 entry is unchanged).

## 2. Native arm64 CI build and the latest tag

- [x] 2.1 In `.github/workflows/build.yml`, change the `build` job's `runs-on` to `ubuntu-24.04-arm` and update the header comment to say CI builds and tests on native arm64; leave `publish` on `ubuntu-latest`; verify with `git diff` that no other build-job step changed.
- [x] 2.2 In the `publish` job, tag the loaded image as both `ghcr.io/${GITHUB_REPOSITORY,,}:$VERSION` and `ghcr.io/${GITHUB_REPOSITORY,,}:latest` and push both; verify by reading the job that it still has no checkout step, `packages: write` is its only extra permission, and login still uses `--password-stdin`.
- [x] 2.3 Validate the workflow syntax in a container (for example a digest-pinned `rhysd/actionlint` image with the project mounted read-only, confirmed with the user first) or, if the user declines, by the PR's CI run; verify zero findings. Note: the user declined actionlint; the YAML was checked to parse with `python3 -I -c 'import yaml; yaml.safe_load(open(".github/workflows/build.yml"))'`, and full workflow validation is done by this change's PR CI run (task 3.1).

## 3. Integration checks

- [x] 3.1 Push the branch and check this change's PR CI run: the `build` job runs on an arm64 runner, the `docker-compose` shim works (the runner image provides the `docker compose` plugin), and `./build.sh all` passes including the Trivy scan of the arm64 images; verify the `publish` job is skipped on the pull request. Note: the PR run never ran, because pull request runs from the fork wait for the owner's approval. Observed instead on the default branch: in run 52043081824 (push to `master`, commit d4abe04) the `build` job succeeded on the arm64 runner, including the `docker-compose` shim and `./build.sh all` with the Trivy scan, and the `publish` job succeeded. The skip on pull requests was not observed in a run, only read in `.github/workflows/build.yml`: the job's `if:` requires `github.event_name == 'push'` and the default branch.
- [x] 3.2 Run `openspec validate publish-arm64-image --strict`; verify it reports the change as valid.

## Workflow follow-up

- After merge, confirm the default-branch run pushed `ghcr.io/sigurs/home-dashboard:<VERSION>` and `:latest` to the same `linux/arm64` image, and make the package public if GHCR created it private.
- Archive the change after review, syncing the delta into `openspec/specs/build-pipeline/spec.md`.
