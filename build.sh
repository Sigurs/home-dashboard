#!/usr/bin/env bash
# Containerized build/test/run entry point (PLAN.md §10). Everything runs in
# podman containers; nothing is installed on the host.
set -euo pipefail

cd "$(dirname "$0")"

CONTAINER=${CONTAINER:-podman}
COMPOSE=${COMPOSE:-podman-compose}

# Pinned images (PLAN.md §3). The runtime image digest is pinned in the
# Dockerfile; see NOTES.md.
GOLANG_IMAGE="golang:1.27-trixie@sha256:6fe2543c0b54c17b8b2f76b53fa15c6b4136bcf5bbb2f3f142546d688ca39ae8"

usage() {
	cat <<EOF
usage: ./build.sh <command>

  tidy   go mod tidy — the only command that writes to the project
  lint   gofmt -l and go vet in the golang container
  test   go test -race -count=1 ./... via the compose test profile
  image  build the dashboard and mockapi images; fail if dashboard is >= 30 MB
  up     compose up -d --build
  down   compose down
  logs   follow the compose logs

(scan, smoke and all arrive in later phases)
EOF
}

# gorun <ro|rw> <cmd…>: run a command in the pinned golang container with
# the project mounted at /src. Only tidy may use rw.
gorun() {
	local mode=$1
	shift
	"$CONTAINER" run --rm -v "$PWD:/src:$mode" -w /src "$GOLANG_IMAGE" "$@"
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
		# project).
		cp -a /src /tmp/src
		cd /tmp/src
		go generate ./...
		go vet ./...
	'
}

cmd_test() {
	timeout 600 "$COMPOSE" --profile test run --rm test
}

cmd_image() {
	local tag="home-dashboard:$(cat VERSION)"
	"$CONTAINER" build --target dashboard -t "$tag" .

	# Print the size and enforce the 30 MB budget (PLAN.md §3).
	local size
	size=$("$CONTAINER" image inspect --format "{{.Size}}" "$tag")
	echo "image $tag: $((size / 1024 / 1024)) MiB ($size bytes)"
	if [ "$size" -ge $((30 * 1024 * 1024)) ]; then
		echo "image is $size bytes, at or above the 30 MiB limit" >&2
		exit 1
	fi

	# The mockapi test double (phase 6) gets the same budget check.
	local mocktag="home-dashboard-mockapi:$(cat VERSION)"
	"$CONTAINER" build --target mockapi -t "$mocktag" .
	size=$("$CONTAINER" image inspect --format "{{.Size}}" "$mocktag")
	echo "image $mocktag: $((size / 1024 / 1024)) MiB ($size bytes)"
	if [ "$size" -ge $((30 * 1024 * 1024)) ]; then
		echo "image is $size bytes, at or above the 30 MiB limit" >&2
		exit 1
	fi
}

cmd_up() {
	"$COMPOSE" up -d --build
}

cmd_down() {
	"$COMPOSE" down
}

cmd_logs() {
	"$COMPOSE" logs -f
}

cmd=${1:-}
case "$cmd" in
	tidy) cmd_tidy ;;
	lint) cmd_lint ;;
	test) cmd_test ;;
	image) cmd_image ;;
	up) cmd_up ;;
	down) cmd_down ;;
	logs) cmd_logs ;;
	*)
		usage
		exit 1
		;;
esac