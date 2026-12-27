# Tasks

## 1. Build

- [x] 1.1 `Dockerfile`: add `ARG VERSION=dev` directly before the two `go build` lines, use `${VERSION}` in both instead of `$(cat VERSION)`, and update the comment. Verify: `podman build --target dashboard` without a build argument succeeds.
- [x] 1.2 `build.sh`: export `VERSION` with default `dev`, use it for all tags in `image` and `scan`, and pass it quoted as a build argument for `dashboard` and `mockapi`. Delete the `VERSION` file. Verify: `./build.sh image` tags the three images `dev`; `VERSION=2026.01.02-abcdef0-1 ./build.sh image` tags them with that version.
- [x] 1.3 Verify the cache: in the second build of 1.2, the output marks `go mod download` and `go generate` as cached, and only the steps after `ARG` run.
- [x] 1.4 `compose.yaml`: pass `VERSION` as a build argument to `dashboard` and `mockapi`, default `dev`. Verify: after 1.2, `VERSION=2026.01.02-abcdef0-1 ./build.sh up` compiles nothing; `/dashboard` in `home-dashboard:local` and in `home-dashboard:2026.01.02-abcdef0-1` has the same checksum (`podman create`, `podman cp`, `sha256sum`); `curl -s localhost:8080/about` shows exactly that version. After `./build.sh up` without `VERSION` it shows `dev`. End with `./build.sh down`.
- [x] 1.5 `build.sh`: let smoke check 5 also require the version, as in design.md, and update its label. Verify: `./build.sh smoke` passes; with the `-X` path misspelled for a moment, check 5 prints FAIL.
- [x] 1.6 Remove the test images tagged `2026.01.02-abcdef0-1`. Verify: `podman images` does not list the tag.

## 2. CI

- [x] 2.1 `.github/workflows/build.yml`: add the version step after checkout, pass its output as `VERSION` through `env:` to the `./build.sh all` and save steps, and point the job output at it. Verify: the file parses (`python3 -I -c 'import yaml; yaml.safe_load(open(".github/workflows/build.yml"))'`), no `run:` contains `${{`, and the diff leaves the `publish` job and all `permissions` untouched.
- [x] 2.2 Verify the step's script in a scratch repository outside the project, with a commit whose committer date is just after midnight at `+0200`, and with `GITHUB_SHA`, `GITHUB_RUN_NUMBER=57` and `GITHUB_OUTPUT` set: the version has the previous day's date and matches `^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-f]{7}-57$`.

## 3. Documentation

- [x] 3.1 Update `docs/guide.md` (image tag in the install steps, `image` in the command table, about page), `PLAN.md` (§4 file list, §9 version, §10 Dockerfile, `image` and smoke check 5) and the comment on `Version` in `internal/about/about.go`; add an entry to `NOTES.md`. Verify: `git grep -nE 'cat VERSION|VERSION. file'` finds nothing outside `NOTES.md` and `openspec/`; read the comment in `about.go` separately, because it breaks `$(cat VERSION)` over two lines.

## 4. Final check

- [x] 4.1 Run `./build.sh all` and `./build.sh visual`. Verify: lint, test, image, scan, smoke and visual pass.

## Workflow follow-up

- Done: `publish-arm64-image` is archived (see design.md, Rollout).
- On the pull request, check that the CI run passes and `publish` is skipped.
- After the merge, check that GHCR has the new tag and `latest` with the same digest, and that `0.1.0` still has its old one. Then update gitops.
