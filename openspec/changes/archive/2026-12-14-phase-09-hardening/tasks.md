# Tasks: phase-09-hardening

## 1. build.sh scan

- [x] 1.1 `TRIVY_IMAGE` variable pinned to the §3 digest
  (`docker.io/aquasec/trivy@sha256:2549d88efbca87517ad102cbd43e741624b5ecd04cb86fa17798774f5a80844c`) next to `GOLANG_IMAGE`, with the "verified resolvable from the local store, prints 0.77.0" note.
- [x] 1.2 `cmd_scan`: `timeout 600` + `trivy fs` on the project — container with `-v "$PWD:/src:ro"`, DB cache in the named volume `trivy-db` mounted at `/cache` (`--cache-dir /cache`), `-w /src`, `--severity CRITICAL,HIGH --exit-code 1`, no socket, no credentials (comments: named-volume DB cache, read-only mount).
- [x] 1.3 `cmd_scan` image targets: for `home-dashboard:$(cat VERSION)` and `home-dashboard-mockapi:$(cat VERSION)` — `mktemp -d` scratch dir removed by an EXIT trap (comment: why mktemp over an in-repo dir), `podman save -o` each image into it, then the same container pattern with the scratch dir mounted read-only and `--input /scan/<name>.tar`, `timeout 600`, `--severity CRITICAL,HIGH --exit-code 1`, no socket.
- [x] 1.4 Findings disposition per PLAN row 9: fix what is genuinely ours (compose.yaml/Dockerfile/config.compose.yaml); record third-party CVEs (CVE, package, installed, fixed) and deliberate-choice findings in NOTES.md; `.trivyignore` entry only with a per-line reason comment when a finding must not fail the build. Findings in the untracked deploy files are recorded, never fixed by editing them.
- [x] 1.5 Wire `scan` into the usage text and the `case` dispatch.

## 2. build.sh smoke

- [x] 2.1 `cmd_smoke`: `cmd_up`, then `trap cmd_down EXIT` immediately after (comment: cleanup on any failure path, including the health-wait timeout); health wait `timeout 120 bash -c 'until curl -fsS -o /dev/null http://localhost:8080/healthz; do sleep 2; done'`; a PASS/FAIL runner that prints `PASS <label>`/`FAIL <label>` per check and exits non-zero if any failed (plain curl + grep, localhost only).
- [x] 2.2 Check 1 — index: `/` 200 (curl `-f`) and contains the `seedExamples` titles `ArgoCD`, `Notes`, `Chat`.
- [x] 2.3 Check 2 — fragments: `tiles`, `checks`, `electricity`, `internet`, `wifi`, `health`, `devices` all 200; then poll `/fragment/electricity` (bounded 60 s — comment: the startup price fetch races the mockapi start) until it contains `c/kWh`.
- [x] 2.4 Check 3 — bookmark POST: scrape the first `name="group_id" value="…"` from `/` (comment: the export has no ids; the db volume outlives the run); same-origin POST (`Origin: http://localhost:8080`, fields `group_id`, `title`, `url`) → 303; the same POST with `-H 'Origin: http://evil.example'` → 403 (the header is sent explicitly).
- [x] 2.5 Check 4 — export: `/api/export` pipes through `python3 -m json.tool` (comment: present on the host, nothing installed) and the raw body contains the check-3 bookmark title.
- [x] 2.6 Check 5 — about: `/about` contains `github.com/jackc/pgx/v5`.
- [x] 2.7 Wire `smoke` into the usage text and the `case` dispatch.

## 3. build.sh all + docs

- [x] 3.1 `cmd_all`: `cmd_lint; cmd_test; cmd_image; cmd_scan; cmd_smoke` in that order (comment: `set -e` stops at the first failure; smoke's EXIT trap tears the stack down at script exit). Wire into the usage text and dispatch; remove the "(scan, smoke and all arrive in later phases)" line.
- [x] 3.2 README build.sh table: add the `scan`, `smoke` and `all` rows; drop the "planned for the hardening phase" note.

## 4. Tests

- [x] 4.1 No Go tests for build.sh (bash; recorded: the row-9 check exercises it end to end). Confirm `./build.sh lint` and `./build.sh test` stay green — no Go files change in this phase.

## 5. NOTES.md finalization (PLAN row 9)

- [x] 5.1 Status: phase 9 entry (`build.sh all` result per stage).
- [x] 5.2 Decisions: phase-9 entries (digest pin verified locally, scan container pattern, mktemp+trap scratch, EXIT-trap cleanup, group-id scrape, python3 json.tool, leftover smoke bookmark, inline smoke logic, no Go tests) — all earlier decisions stand.
- [x] 5.3 Trivy findings record: every finding with CVE, package, installed and fixed versions (where applicable) and its disposition (fixed / recorded / `.trivyignore`-with-reason); Blocked: none or what applies; Proposed: future ideas noticed during the run.
- [x] 5.4 "Owner must check by hand" section: (a) visual look in a browser, (b) real-router verification with the exact commands (source `.env.local`, point a config at the real router — no values leaked), (c) the §9 config-example question (config.example.yaml carries the owner-approved `websearch_url` line — should PLAN.md §9 be updated to match?), (d) the deployment files (`compose.deploy.yaml`/`config.deploy.yaml` — owner runs them per the README/handoff; note `insecure_skip_verify: true` and the MIKROTIK_URL-no-`/rest`-suffix requirement). No timestamps (§0).

## 6. Phase check (PLAN.md §11 row 9) — acceptance criteria

- [x] 6.1 `./build.sh all` passes end to end (lint, test, image, scan, smoke — every smoke check PASS, Trivy exit 0 after dispositions).
- [x] 6.2 `./build.sh lint` and `./build.sh test` re-run green (no regressions).
- [x] 6.3 `openspec validate phase-09-hardening` passes; all tasks ticked; NOTES.md finalized; no timestamps, no secrets, no `.env*` reads, deploy files untouched, scratch tars cleaned up (`git status` clean apart from the openspec change + NOTES/README/build.sh edits).