#!/usr/bin/env bash
# Containerized build/test/run entry point (PLAN.md §10). Everything runs in
# podman containers; nothing is installed on the host.
set -euo pipefail

cd "$(dirname "$0")"

CONTAINER=${CONTAINER:-podman}
COMPOSE=${COMPOSE:-podman-compose}
# The version shown on /about and the tag of the images `image` builds. CI
# sets it. Exported because compose.yaml passes it to its builds.
export VERSION=${VERSION:-dev}

# Pinned images (PLAN.md §3). The runtime image digest is pinned in the
# Dockerfile; see NOTES.md.
GOLANG_IMAGE="golang:1.27-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c"
# Trivy runs ONLY as a container, pinned by the §3 digest. Verified before
# use: the digest resolves from the local podman store without network and
# `trivy --version` prints 0.77.0 (see NOTES.md).
TRIVY_IMAGE="docker.io/aquasec/trivy@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36"

# The smoke checks talk to the compose stack's published port only
# (localhost). Exported so the `bash -c` polling loops can see it.
export SMOKE_BASE=http://localhost:8080
# The browser image of `visual`.
VISUAL_IMAGE=home-dashboard-visual:local
# The bookmark the smoke run adds (checks 3 and 4).
SMOKE_BOOKMARK="Smoke test bookmark"

usage() {
	cat <<EOF
usage: ./build.sh <command>

  tidy   go mod tidy — the only command that writes to the project, except
         that visual writes its output folder
  lint   gofmt -l and go vet in the golang container
  test   go test -race -count=1 ./... via the compose test profile
  image  build the dashboard, mockapi and snmpd images; fail if one of the
         first two is >= 30 MB
  scan   trivy fs on the project + trivy image per built image (podman save,
         no socket); exit 1 on any CRITICAL/HIGH finding
  up     compose up -d --build
  down   compose down
  logs   follow the compose logs
  smoke  up, wait for /healthz, run the five PLAN.md §10 checks, then down
  visual  screenshots and layout checks of the page with mock data, in a
         temporary stack; the images go to tools/visual/out
  all    lint test image scan smoke, in order
  deploy owner's local deployment (compose.deploy.yaml: real router +
         SearXNG — source .env.local first); up -d --build
  deploy-down  stop the deployment stack
EOF
}

# gorun <ro|rw> <cmd…>: run a command in the pinned golang container with
# the project mounted at /src. Only tidy may use rw. VCS stamping is off,
# as in the compose test service: under rootful Docker (CI) the container's
# root does not own the checkout, so git refuses it ("dubious ownership").
gorun() {
	local mode=$1
	shift
	"$CONTAINER" run --rm -e GOFLAGS=-buildvcs=false -v "$PWD:/src:$mode" -w /src "$GOLANG_IMAGE" "$@"
}

cmd_tidy() {
	gorun rw go mod tidy
}

cmd_lint() {
	gorun ro bash -c '
		set -euo pipefail
		out=$(gofmt -l .)
		if [ -n "$out" ]; then
			echo "gofmt needed:" >&2
			echo "$out" >&2
			exit 1
		fi
		# go vet type-checks, so the licenses.json the about package
		# embeds must exist: generate it in a writable copy (the mount
		# stays read-only; tidy remains the only command writing to the
		# project, except that visual writes its output folder).
		cp -a /src /tmp/src
		cd /tmp/src
		go generate ./...
		go vet ./...
	'
}

cmd_test() {
	# `run` does not rebuild a dependency's image, so build the agent first.
	timeout 600 "$COMPOSE" build snmpd
	timeout 600 "$COMPOSE" --profile test run --rm test
}

cmd_image() {
	local tag="home-dashboard:$VERSION"
	"$CONTAINER" build --build-arg "VERSION=$VERSION" --target dashboard -t "$tag" .

	# Print the size and enforce the 30 MB budget (PLAN.md §3).
	local size
	size=$("$CONTAINER" image inspect --format "{{.Size}}" "$tag")
	echo "image $tag: $((size / 1024 / 1024)) MiB ($size bytes)"
	if [ "$size" -ge $((30 * 1024 * 1024)) ]; then
		echo "image is $size bytes, at or above the 30 MiB limit" >&2
		exit 1
	fi

	# The mockapi test double (phase 6) gets the same budget check.
	local mocktag="home-dashboard-mockapi:$VERSION"
	"$CONTAINER" build --build-arg "VERSION=$VERSION" --target mockapi -t "$mocktag" .
	size=$("$CONTAINER" image inspect --format "{{.Size}}" "$mocktag")
	echo "image $mocktag: $((size / 1024 / 1024)) MiB ($size bytes)"
	if [ "$size" -ge $((30 * 1024 * 1024)) ]; then
		echo "image is $size bytes, at or above the 30 MiB limit" >&2
		exit 1
	fi

	# The snmpd test agent: never deployed, so it has no size budget.
	"$CONTAINER" build --target snmpd -t "home-dashboard-snmpd:$VERSION" .
}

# --force-recreate: podman-compose 1.5 rebuilds the image with --build but
# keeps a running container when only the image changed (compose config
# untouched) — code-only changes would not reach the page. Force recreation
# on every up; the db restart takes seconds and its data lives in the
# named volume.
cmd_up() {
	"$COMPOSE" up -d --build --force-recreate
}

cmd_down() {
	"$COMPOSE" down
}

cmd_logs() {
	"$COMPOSE" logs -f
}

# The owner's local deployment (compose.deploy.yaml + config.deploy.yaml —
# the real router and SearXNG, not the PLAN's mockapi test stack). Secrets
# come from the HOST environment: the owner sources .env.local first, and
# compose passes the variables through. Warn (never print values) when the
# router variables are missing — the page still works, the router panels
# just have nothing to show.
#
# -p gives the deployment its OWN compose project (home-dashboard-deploy):
# container names then never collide with the test stack's (home-dashboard),
# so ./build.sh up/test/smoke cannot clobber a running deployment (that
# happened once — see NOTES.md). Both stacks still bind host port 8080, so
# run one at a time.
DEPLOY_PROJECT=home-dashboard-deploy

cmd_deploy() {
	local var
	for var in MIKROTIK_URL MIKROTIK_USERNAME MIKROTIK_PASSWORD; do
		if [ -z "${!var:-}" ]; then
			echo "deploy: warning: $var is unset — source .env.local first:" >&2
			echo "  set -a; . ./.env.local; set +a" >&2
		fi
	done
	"$COMPOSE" -p "$DEPLOY_PROJECT" -f compose.deploy.yaml up -d --build --force-recreate
}

cmd_deploy_down() {
	"$COMPOSE" -p "$DEPLOY_PROJECT" -f compose.deploy.yaml down
}

# smoke_check <label> <function>: run one smoke check and print its
# PASS/FAIL line. The failure flag is a global because the checks run
# inside a function of their own (set -e stays out of their way there).
SMOKE_FAILED=0
smoke_check() {
	local label=$1 fn=$2
	if "$fn"; then
		echo "PASS  $label"
	else
		echo "FAIL  $label"
		SMOKE_FAILED=1
	fi
}

# The five PLAN.md §10 smoke checks. Each returns non-zero on failure;
# they use only curl and grep against localhost (plus the host's python3
# as the JSON parser for check 4 — already installed, nothing added).

# 1. The index returns 200 and shows the seeded short links.
smoke_index() {
	local body title
	body=$(curl -fsS "$SMOKE_BASE/") || return 1
	for title in ArgoCD Notes Chat; do
		grep -q "$title" <<<"$body" || return 1
	done
}

# 2. Every fragment returns 200, and the electricity fragment shows a
# price. The startup price fetch runs in a goroutine and races the
# mockapi container's start (the fetcher only retries every 30 min), so
# the c/kWh assertion polls for a bounded 60 s instead of checking once.
smoke_fragments() {
	local name
	for name in checks electricity internet wifi devices prs; do
		curl -fsS -o /dev/null "$SMOKE_BASE/fragment/$name" || return 1
	done
	timeout 60 bash -c '
		until curl -fsS "$SMOKE_BASE/fragment/electricity" | grep -q "c/kWh"; do
			sleep 2
		done'
}

# 3. A same-origin POST adds a bookmark (303 PRG), and the same POST
# claiming a foreign Origin is refused with 403.
smoke_bookmark() {
	# The group id is scraped from the index page's own add-bookmark
	# form: /api/export carries no ids and the db volume outlives the
	# run, so the seed group's id is whatever it happens to be.
	local group_id
	group_id=$(curl -fsS "$SMOKE_BASE/" |
		grep -o 'name="group_id" value="[0-9]*"' | head -1 |
		grep -o '[0-9]*')
	[ -n "$group_id" ] || return 1

	local code
	# A browser sends its own Origin on form posts, so send it
	# explicitly here too (curl would not).
	code=$(curl -s -o /dev/null -w '%{http_code}' -X POST \
		-H "Origin: $SMOKE_BASE" \
		--data-urlencode "group_id=$group_id" \
		--data-urlencode "title=$SMOKE_BOOKMARK" \
		--data-urlencode "url=https://smoke.example.com" \
		"$SMOKE_BASE/bookmarks")
	[ "$code" = 303 ] || return 1

	# The evil Origin header is sent explicitly — the check must not
	# pass on curl's defaults.
	code=$(curl -s -o /dev/null -w '%{http_code}' -X POST \
		-H 'Origin: http://evil.example' \
		--data-urlencode "group_id=$group_id" \
		--data-urlencode "title=$SMOKE_BOOKMARK (evil)" \
		--data-urlencode "url=https://evil.example.com" \
		"$SMOKE_BASE/bookmarks")
	[ "$code" = 403 ]
}

# 4. /api/export is valid JSON and includes the bookmark from check 3.
smoke_export() {
	local body
	body=$(curl -fsS "$SMOKE_BASE/api/export") || return 1
	python3 -m json.tool <<<"$body" >/dev/null || return 1
	grep -q "$SMOKE_BOOKMARK" <<<"$body"
}

# 5. /about lists the pgx module and shows the version of this build (§10
# smoke check 5). The linker silently ignores a wrong -X path, so only this
# check notices a version that did not reach the binary.
smoke_about() {
	# Read the page first: piped into grep -q, curl fails with "Failed
	# writing body" once grep exits early, and pipefail fails the check.
	local body
	body=$(curl -fsS "$SMOKE_BASE/about") || return 1
	grep -q 'github.com/jackc/pgx/v5' <<<"$body" || return 1
	grep -qF "version <span class=\"nc-num\">$VERSION</span>" <<<"$body"
}

cmd_scan() {
	# trivy-db is a named volume holding Trivy's vulnerability database
	# cache, so repeat runs don't re-download it (only the first run
	# needs network). The scan containers get no docker/podman socket and
	# no host credentials — just the read-only project, the read-only
	# scratch directory for the image tars, and the DB volume.
	local mounts=(-v "$PWD:/src:ro" -v trivy-db:/cache)
	local flags=(--cache-dir /cache --severity CRITICAL,HIGH --exit-code 1)

	# The git-ignored .env files hold real secrets, and Trivy prints the
	# lines around a finding.
	echo "scan: filesystem (trivy fs)"
	timeout 600 "$CONTAINER" run --rm "${mounts[@]}" -w /src "$TRIVY_IMAGE" \
		fs /src "${flags[@]}" --skip-files '**/.env*'

	# Images: export each with podman save into a scratch directory
	# OUTSIDE the repo (mktemp -d honours TMPDIR; the tars can never end
	# up next to the sources or be committed), then scan the tar with
	# trivy image --input. The EXIT trap removes the scratch dir on every
	# exit path — success, failure or timeout. The double quotes expand
	# $scratch now: a trap fires after cmd_scan returned, when the local
	# variable is already gone.
	local scratch image
	local images=("home-dashboard:$VERSION" "home-dashboard-mockapi:$VERSION"
		"home-dashboard-snmpd:$VERSION")
	# Only `visual` builds the browser image, so it may not exist (CI).
	if "$CONTAINER" image inspect "$VISUAL_IMAGE" &>/dev/null; then
		images+=("$VISUAL_IMAGE")
	fi
	scratch=$(mktemp -d)
	trap "rm -rf '$scratch'" EXIT
	for image in "${images[@]}"; do
		echo "scan: image $image"
		"$CONTAINER" save -o "$scratch/${image%%:*}.tar" "$image"
		timeout 600 "$CONTAINER" run --rm "${mounts[@]}" -v "$scratch:/scan:ro" \
			-w /src "$TRIVY_IMAGE" \
			image --input "/scan/${image%%:*}.tar" "${flags[@]}"
	done
	# Remove the scratch dir now; the EXIT trap stays armed as the safety
	# net for the failure/timeout paths above. Clear the trap afterwards
	# so a later subcommand (`all` runs smoke after scan) sets up its own.
	rm -rf "$scratch"
	trap - EXIT
}

cmd_smoke() {
	cmd_up

	# trap-for-cleanup: `down` runs on EVERY exit path — a failed check,
	# the health-wait timeout, Ctrl-C — not just after the happy path.
	# The trap stays armed until the script exits, which for `all` is
	# exactly when smoke is done, so `all` also leaves the stack down.
	trap cmd_down EXIT

	# Wait for /healthz; the timeout IS the §10 120 s budget, the loop
	# just retries until curl succeeds.
	timeout 120 bash -c '
		until curl -fsS -o /dev/null "$SMOKE_BASE/healthz"; do
			sleep 2
		done'

	smoke_check "1 index: 200 with the seeded short-link titles" smoke_index
	smoke_check "2 fragments: all 200, electricity shows c/kWh" smoke_fragments
	smoke_check "3 bookmark: same-origin 303, evil Origin 403" smoke_bookmark
	smoke_check "4 export: valid JSON with the new bookmark" smoke_export
	smoke_check "5 about: lists github.com/jackc/pgx/v5, shows version $VERSION" smoke_about

	if [ "$SMOKE_FAILED" -ne 0 ]; then
		echo "smoke: FAILED"
		return 1
	fi
	echo "smoke: all checks passed"
}

# The temporary stack of `visual` has its own compose project and image tags, so
# it never touches the local stack or the deployment.
VISUAL_PROJECT=home-dashboard-visual

visual_compose() {
	"$COMPOSE" -p "$VISUAL_PROJECT" -f tools/visual/compose.yaml "$@"
}

visual_down() {
	# The browser first: it would keep the network in use.
	"$CONTAINER" rm -f -t 0 --ignore "$VISUAL_PROJECT-browser"
	visual_compose down -v
}

cmd_visual() {
	"$CONTAINER" build -q -t "$VISUAL_IMAGE" tools/visual
	# One at a time: both images share the build stage, so the second one
	# finds it in the cache instead of compiling again.
	visual_compose --parallel 1 build

	# Remove what a killed run left; the trap removes this run's stack on
	# every exit path, Ctrl-C included.
	visual_down &>/dev/null
	trap visual_down EXIT
	# podman exec exits normally on Ctrl-C, and bash would then just go on.
	trap 'exit 130' INT
	visual_compose up -d

	# --foreground: otherwise Ctrl-C does not reach the command.
	timeout --foreground 60 bash -c '
		until "$0" exec "$1" /dashboard healthcheck; do
			sleep 1
		done' "$CONTAINER" "${VISUAL_PROJECT}_dashboard_1"
	"$CONTAINER" exec -i "${VISUAL_PROJECT}_db_1" \
		psql -q -U postgres -v ON_ERROR_STOP=1 <tools/visual/seed.sql >/dev/null

	mkdir -p tools/visual/out
	rm -f tools/visual/out/*.png
	"$CONTAINER" run --rm --name "$VISUAL_PROJECT-browser" --timeout 120 \
		--network "${VISUAL_PROJECT}_mock" --read-only --tmpfs /tmp \
		--cap-drop=ALL --security-opt no-new-privileges \
		--userns=keep-id --user "$(id -u):$(id -g)" \
		-v "$PWD/tools/visual:/visual:ro" -v "$PWD/tools/visual/out:/out" \
		"$VISUAL_IMAGE"
	echo "visual: images in tools/visual/out"
}

cmd_all() {
	# §10: every stage, in order; set -e stops at the first failure.
	cmd_lint
	cmd_test
	cmd_image
	cmd_scan
	cmd_smoke
}

cmd=${1:-}
case "$cmd" in
	tidy) cmd_tidy ;;
	lint) cmd_lint ;;
	test) cmd_test ;;
	image) cmd_image ;;
	scan) cmd_scan ;;
	up) cmd_up ;;
	down) cmd_down ;;
	logs) cmd_logs ;;
	smoke) cmd_smoke ;;
	visual) cmd_visual ;;
	all) cmd_all ;;
	deploy) cmd_deploy ;;
	deploy-down) cmd_deploy_down ;;
	*)
		usage
		exit 1
		;;
esac