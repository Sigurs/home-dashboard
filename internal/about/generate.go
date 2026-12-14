package about

// go generate runs the license generator (PLAN.md §9), which writes
// licenses.json — the file embedded in about.go. The Dockerfile, the
// compose test service and build.sh lint all run `go generate ./...`
// before compiling. The absolute package path keeps the directive working
// from any directory inside the module (go generate executes it from the
// directory of this file, internal/about/); the tool finds the repo root
// itself.
//
//go:generate go run github.com/sigurs/home-dashboard/tools/genlicenses
