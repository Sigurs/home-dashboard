# Design: phase-09-hardening

## Context

PLAN.md §10 fixes the three remaining build.sh subcommands: `scan`
("`trivy fs` on the project (read-only mount). Then, for each image,
`podman save` it to the scratch directory and run `trivy image --input`,
with no socket. Exit code 1 on CRITICAL/HIGH. Trivy's database cache goes
in a named volume."), `smoke` ("`up`, wait for `/healthz`, then run the
smoke checks below with curl, then `down`") with the five numbered checks,
and `all` (`lint test image scan smoke`), plus the time limits ("`timeout
600` around test and scan, and `timeout 120` for waiting on health").
§11 row 9 is the acceptance check. §3 pins Trivy at
`aquasec/trivy:0.77.0@sha256:2549d88efbca87517ad102cbd43e741624b5ecd04c…`.
Everything else is built: build.sh has tidy/lint/test/image/up/down/logs
(`cmd_*` functions, `set -euo pipefail`, `CONTAINER`/`COMPOSE` variables);
the seed titles are `ArgoCD`/`Notes`/`Chat` (`internal/store/links.go`
`seedExamples`); the bookmark form is `POST /bookmarks` with fields
`group_id`, `title`, `url`, `description`, `icon_url`, and the index page
renders a hidden `group_id` input per group; `/api/export` returns
`{shortlinks, groups:[{name, bookmarks:[…]}]}` **without ids**; the seven
fragment names are whitelisted in `internal/links`; `/about` lists the
modules. The host has podman 5.7 (no docker), curl, grep and python3.
`compose.deploy.yaml`/`config.deploy.yaml` are the orchestrator's
owner-deployment files: out of scope, but visible to `trivy fs`.

## Goals / Non-Goals

**Goals:** `./build.sh all` passing end to end; a hardened, pinned,
container-only Trivy scan (fs + both images, no socket, cached DB, exit 1
on CRITICAL/HIGH, findings dispositioned per row 9); the five §10 smoke
checks with PASS/FAIL output and guaranteed cleanup; finalized NOTES.md.

**Non-Goals:** no new Go dependencies (§3) and no Go code changes; no new
images beyond the pinned Trivy one; no `.trivyignore` without a per-line
reason; no edits to `compose.deploy.yaml`/`config.deploy.yaml`; no host
installs; no timestamps in committed files (§0).

## Decisions

### Trivy pinned by digest, resolved from the local store (recorded)

`TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:2549d88efbca87517ad102cbd43e741624b5ecd04cb86fa17798774f5a80844c"`
— the §3 digest. Verified before writing any code:
`podman run --rm --entrypoint "" <digest-ref> trivy --version` resolves
from the local podman store **without network** and prints `Version:
0.77.0`, so no tag fallback is needed (the fallback path — tag the local
image and pin by tag — stays unused).

### Scan container pattern (recorded)

One container invocation per target, always:

```
podman run --rm \
  -v "$PWD:/src:ro"            # project read-only (fs target; also gives
                               # .trivyignore to the image scans) \
  -v trivy-db:/cache           # named volume: the DB cache survives
                               # between runs, so only the first run needs
                               # network to fetch it \
  -w /src "$TRIVY_IMAGE" \
  <fs|image> … --cache-dir /cache --severity CRITICAL,HIGH --exit-code 1
```

The image target additionally mounts the scratch directory read-only and
passes `--input /scan/<name>.tar`. **No `-v /var/run/docker.sock` or
podman socket anywhere** — `podman save` runs on the host (it is the
container engine's own export path, not a container), and the scan
container only ever sees a tar file. Both targets wrapped in
`timeout 600` (§10). The trivy container runs with its default user and
gets no host credentials; the DB volume is the only writable mount, and
it is a volume, not the project.

### Image scan: `podman save -o` to `mktemp -d`, cleaned by an EXIT trap (recorded)

Chosen over the alternatives: a gitignored in-repo scratch dir (would put
multi-hundred-MB tars next to the sources and need a `.gitignore` entry)
and piping `podman save` straight into trivy's stdin (not a documented
`--input` mode). `mktemp -d` honours `TMPDIR`, lands outside the repo (so
nothing can be committed by accident), and a `trap … EXIT` inside
`cmd_scan` removes it on success, failure or timeout. The tarballs are
scanned one after the other (dashboard, then mockapi) from the same
scratch dir; both are the images `cmd_image` tagged
`home-dashboard:$(cat VERSION)` / `home-dashboard-mockapi:$(cat VERSION)`,
so `all`'s ordering (image before scan) guarantees they exist; running
`scan` alone on a tree without the images fails loudly from `podman save`
— acceptable for a build script.

### Findings disposition (recorded, per PLAN row 9)

Whatever `scan` reports is handled in this order: (1) genuinely ours
(a real misconfiguration in `compose.yaml`, `Dockerfile` or
`config.compose.yaml`) → **fix it**; (2) third-party CVE with a fixed
version → record CVE, package, installed and fixed versions in NOTES.md;
upgrade only if the fix does not touch a §3 pin (it cannot — the pins are
frozen); (3) third-party CVE without a fixed version, or a finding on a
deliberate choice the plan sanctions (the dummy `dashboard` DB password
in the compose-local files, §0) → record in NOTES.md and, **only if it
must not fail the build**, add a `.trivyignore` entry with the reason as
a comment on its line. A `.trivyignore` without per-line reasons is not
allowed (row 9). Findings in the untracked `compose.deploy.yaml` /
`config.deploy.yaml` are recorded, never fixed by editing those files and
never committed.

### Smoke: EXIT trap for `down`, and the check details (recorded)

`cmd_smoke` runs `cmd_up`, sets `trap cmd_down EXIT` immediately after,
then polls health. The trap (instead of sequencing `down` after every
check branch) guarantees cleanup on any failure path — including the
`timeout 120` health-wait kill — with one line of code. The trap stays
armed until script exit; under `all` that is exactly when smoke finishes,
so `down` runs at the end of `all` as §10's table implies.

- **Health wait:** `timeout 120 bash -c 'until curl -fsS -o /dev/null
  http://localhost:8080/healthz; do sleep 2; done'` — the §10 120 s
  budget expressed as the timeout itself, no hand-rolled counter.
- **Check 1** greps `/` for the three `seedExamples` titles. The db
  volume persists across runs, but seeding only ever ADDS rows when the
  tables are empty and nothing in the workflow deletes the seeds, so the
  titles are present on every run after the first.
- **Check 2** requires all seven fragments to return 200, then polls
  `/fragment/electricity` until it contains `c/kWh` (bounded, 60 s): the
  startup price fetch runs in a goroutine and races the mockapi
  container's start, so an immediate assertion could see "No data." even
  in a healthy stack. (The fetcher only retries every 30 min, so this is
  a real race, not superstition.)
- **Check 3** scrapes the first `name="group_id" value="…"` from the
  index page's own add-bookmark form rather than assuming id 1: the
  export shape carries no ids and the db volume outlives the run, so the
  seed group's id is whatever it happens to be. The good POST sends
  `Origin: http://localhost:8080` (a real same-origin form post) and must
  answer 303; the evil POST sends `Origin: http://evil.example` and must
  answer 403 — the header is sent explicitly (`-H`), never assumed from
  curl's defaults.
- **Check 4** pipes `/api/export` through `python3 -m json.tool`
  (present on the host — the owner writes Python — so nothing is
  installed; the golang container was the alternative and would need a
  host-networked container just to parse a string) and greps the raw
  export for the bookmark title added in check 3.
- **Check 5** greps `/about` for `github.com/jackc/pgx/v5`.
- **The smoke bookmark is left behind** in the db volume: deleting it
  would need its id, which no endpoint exposes (the export has no ids),
  and a stale extra bookmark in the LOCAL test stack's data is harmless.
  Recorded rather than engineered around.
- **PASS/FAIL output:** each check is a small bash function returning
  0/1; the runner prints `PASS <label>` / `FAIL <label>` and remembers
  the first failure for the exit code. Plain curl + grep (+ the json
  tool), localhost only, no new dependencies.

### Smoke logic stays inline in build.sh; no new Go tests (recorded)

build.sh is bash. Extracting the checks into a testable unit would mean
either a Go test harness that shells out to curl (new test code for
scripts, still needing a running stack) or sourcing gymnastics in bash.
The §11 row 9 check exercises the whole script end to end, which is the
real test. Existing Go tests are untouched and must stay green.

### `all` is a plain sequence (recorded)

`cmd_all() { cmd_lint; cmd_test; cmd_image; cmd_scan; cmd_smoke; }` —
under `set -e` the first failing stage stops the run, which is exactly
the §10 table's semantics. No trap juggling: smoke's own EXIT trap fires
at script exit and tears the stack down.

### Usage text and README (recorded)

The usage heredoc loses its "(scan, smoke and all arrive in later
phases)" line and gains the three commands; the README's build.sh table
gains the same three rows and loses the "planned" note — leaving either
stale would document the script incorrectly.

## Risks / Trade-offs

- **First `scan` run needs network** (Trivy DB download into the named
  volume) — sanctioned by the task; later runs are offline.
- **`trivy fs` scans the whole working tree**, including the untracked
  owner-deployment files and the gitignored `.env.local`; findings there
  are dispositioned by the rules above without editing or committing
  anything (§0: never read `.env*` — the scan reads it as bytes, the
  agent never does; if a secret finding appears it is recorded, not
  opened).
- **Smoke mutates the local db volume** (one extra bookmark per run) —
  accepted above.
- **Trivy DB freshness**: the cached DB ages between runs; `scan` can be
  re-run with `--cache-dir` semantics unchanged (trivy refreshes on its
  own schedule). No `--reset` plumbing added (not asked for).