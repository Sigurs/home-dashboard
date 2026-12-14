# Proposal

## Why

Phase 9 of PLAN.md §11 row 9: "Hardening and wrap-up — `./build.sh all`
passes. Trivy finds no CRITICAL/HIGH issues; if it finds any, record CVE,
package, installed and fixed versions in `NOTES.md` and don't use
`.trivyignore` without a reason. `NOTES.md` written." The build.sh table in
§10 already specifies the three missing subcommands — `scan`, `smoke` and
`all` — and §10 lists the five smoke checks; everything else (lint, test,
image, up/down/logs) is implemented and committed through phase 8.

## What Changes

- **`build.sh scan`** (new): runs Trivy **0.77.0** as a container only,
  pinned by the PLAN.md §3 digest
  (`TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:2549d8…44c"` — verified to
  resolve from the local podman store without network, `trivy --version`
  prints 0.77.0). Two hardened scan targets, both wrapped in
  `timeout 600`, both `--severity CRITICAL,HIGH --exit-code 1`:
  1. `trivy fs` on the project: container with the project mounted
     **read-only**, the Trivy DB cache in a **named volume** (`trivy-db`)
     so repeat runs don't re-download (the first run fetches the DB — that
     needs network and is fine).
  2. each built image (`home-dashboard` AND `home-dashboard-mockapi`):
     `podman save` to a scratch directory (`mktemp -d`, removed by an EXIT
     trap — recorded), then `trivy image --input <tar>` in the same
     container pattern (project + tarball mounted read-only, DB cache in
     the same named volume). **No docker/podman socket is mounted.**
  Findings disposition rules (PLAN row 9): anything genuinely fixable in
  OUR code/config gets fixed; third-party CVEs with no fixed version, or
  false positives on deliberate choices (e.g. the dummy `dashboard` DB
  password in the compose-local files, which §0 allows), are recorded in
  `NOTES.md` (CVE, package, installed and fixed versions) and, only when a
  finding must not fail the build, silenced with a `.trivyignore` entry
  **carrying a per-line reason comment**.
- **`build.sh smoke`** (new): `up`, wait for `/healthz`
  (`timeout 120` polling loop), then the five §10 checks with plain curl +
  grep, then `down` — `down` runs even when a check fails, via an EXIT
  trap (recorded). Each check prints `PASS`/`FAIL` with a short label; any
  `FAIL` makes the command exit non-zero:
  1. `/` returns 200 and contains the seeded short-link titles
     (`ArgoCD`, `Notes`, `Chat` — the `seedExamples` values).
  2. every fragment endpoint (`tiles`, `checks`, `electricity`,
     `internet`, `wifi`, `health`, `devices`) returns 200, and the
     electricity fragment contains `c/kWh` (polled briefly: the startup
     price fetch races the mockapi container start — recorded).
  3. a same-origin `POST /bookmarks` (the real form route; fields
     `group_id`, `title`, `url` — the group id scraped from the index
     page's own add form) adds a bookmark and succeeds, and the same POST
     with `-H 'Origin: http://evil.example'` returns 403.
  4. `/api/export` is valid JSON (validated with `python3 -m json.tool`,
     already present on the host — recorded) and includes the bookmark
     added in check 3.
  5. `/about` lists `github.com/jackc/pgx/v5`.
  No new dependencies: curl, grep and the host's python3 only; smoke
  touches localhost only.
- **`build.sh all`** (new): `lint test image scan smoke` in order
  (`set -e` stops at the first failure). Usage text updated: the
  "(scan, smoke and all arrive in later phases)" line is removed and the
  three commands are documented.
- **README.md**: the build.sh table gains the `scan`, `smoke` and `all`
  rows; the "planned for the hardening phase" note is removed.
- **`NOTES.md` finalized** (row 9): Status (all phases done), Decisions
  (all stand), Blocked, Proposed, the Trivy findings record, and an
  explicit "Owner must check by hand" section (visual look, the real-router
  verification commands, the §9 config-example question, the
  `compose.deploy.yaml`/`config.deploy.yaml` owner-deployment notes).
- **Tests**: build.sh is bash — no Go tests are added for it; the smoke
  logic stays inline in build.sh (recorded: extracting it would add a test
  harness for shell code that the phase check exercises end to end
  anyway). Existing tests must stay green.

Out of scope (recorded): `compose.deploy.yaml` and `config.deploy.yaml`
are the orchestrator's owner-deployment files — not modified, not
referenced from committed files, not committed. `trivy fs` sees them in
the working tree; any finding that touches them is dispositioned by the
rules above without editing them.

## Capabilities

### Modified Capabilities

- `build-pipeline`: the subcommand requirement gains `scan`, `smoke` and
  `all`; two new requirements cover the hardened Trivy scan (pinned image,
  read-only mounts, named-volume DB cache, `podman save` + `--input` for
  images, no socket, exit 1 on CRITICAL/HIGH) and the smoke check (up →
  healthz wait → the five §10 checks → down always, PASS/FAIL output).

## Impact

- Changed files: `build.sh` (scan/smoke/all + usage), `README.md`
  (build.sh table), `NOTES.md` (finalization + findings record), and
  possibly `.trivyignore` (only with per-line reasons) or a fix in
  `compose.yaml`/`Dockerfile`/`config.compose.yaml` if a finding is
  genuinely ours.
- `go.mod` untouched — no new Go dependencies (§3). No new images beyond
  the pinned Trivy one. No timestamps in any committed file (§0).
- No behaviour removed: every existing subcommand keeps working; the
  smoke bookmark it adds is left in the local db volume (harmless;
  recorded).