// Command genlicenses writes internal/about/licenses.json (PLAN.md §9):
// the license of every module linked into ./cmd/dashboard, plus the Go
// standard library and the vendored front-end libraries.
//
// It runs via `go generate ./...` (the directive in internal/about/
// generate.go); the Dockerfile, the compose test service and build.sh
// lint all run go generate before compiling, because internal/about
// embeds the generated file. Stdlib only; no network beyond what the Go
// toolchain itself needs from the module cache; deterministic output.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// licensesPath is the generated file relative to the repo root.
const licensesPath = "internal/about/licenses.json"

// License is one entry of licenses.json. The JSON tags mirror
// internal/about.License so the embedded loader reads them unchanged
// (tools/ stays a standalone command and does not import internal/).
type License struct {
	Module      string `json:"module"`
	Version     string `json:"version"`
	LicenseName string `json:"license_name"`
	Text        string `json:"text"`
}

// vendorNames maps a web/static/vendor/<dir> to the display name and
// version of the library vendored there. The directory name and the
// LICENSE header carry neither (SortableJS's MIT file says only "All
// contributors to Sortable"), and parsing the minified JS banner was
// rejected as fragile; PLAN.md §3 pins the versions instead.
var vendorNames = map[string][2]string{
	"sortable": {"SortableJS", "1.15.7"},
}

func main() {
	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "genlicenses:", err)
		os.Exit(1)
	}
	licenses, err := collect(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "genlicenses:", err)
		os.Exit(1)
	}
	data, err := json.MarshalIndent(licenses, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "genlicenses:", err)
		os.Exit(1)
	}
	data = append(data, '\n')
	out := filepath.Join(root, licensesPath)
	if err := os.WriteFile(out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "genlicenses:", err)
		os.Exit(1)
	}
	fmt.Printf("genlicenses: wrote %s (%d entries)\n", out, len(licenses))
}

// moduleRoot returns the directory holding go.mod. go generate runs the
// directive's command from the directory of the file carrying it
// (internal/about/), not from the repo root, so the root must be found
// from the module file.
func moduleRoot() (string, error) {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	mod := strings.TrimSpace(string(out))
	if mod == "" {
		return "", errors.New("not inside a Go module")
	}
	return filepath.Dir(mod), nil
}

type moduleInfo struct {
	path    string
	version string
	dir     string
}

// goListFormat is the PLAN.md §9 format string, implemented with the
// path/version/dir fields. The {{with .Module}} guard skips the standard
// library, which go list reports without a module (verified on go1.27).
const goListFormat = `{{with .Module}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}`

// linkedModules runs go list -deps over ./cmd/dashboard and returns the
// distinct modules it links, sorted by path. The main module appears with
// an empty version.
func linkedModules(root string) ([]moduleInfo, error) {
	cmd := exec.Command("go", "list", "-deps", "-f", goListFormat, "./cmd/dashboard")
	cmd.Dir = root
	// Show go's own diagnostics on failure instead of a bare exit status.
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var modules []moduleInfo
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || fields[0] == "" {
			continue
		}
		if seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		modules = append(modules, moduleInfo{path: fields[0], version: fields[1], dir: fields[2]})
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].path < modules[j].path })
	return modules, nil
}

// collect builds the full license list from the tree at root: the modules
// linked into ./cmd/dashboard (sorted by path), then the Go standard
// library, then the vendored front-end libraries (sorted by directory).
func collect(root string) ([]License, error) {
	// Bootstrap: go list loads every package, and resolving the
	// //go:embed directive in internal/about needs licenses.json to
	// exist — on a bare checkout it does not yet (the tool is what
	// creates it). Write an empty list first; go list never reads the
	// content, only the file's existence, and the real list replaces it
	// below.
	placeholder := filepath.Join(root, licensesPath)
	if _, err := os.Stat(placeholder); os.IsNotExist(err) {
		if err := os.WriteFile(placeholder, []byte("[]\n"), 0o644); err != nil {
			return nil, fmt.Errorf("writing placeholder %s: %w", placeholder, err)
		}
	}

	modules, err := linkedModules(root)
	if err != nil {
		return nil, err
	}
	licenses := make([]License, 0, len(modules)+len(vendorNames)+1)
	for _, m := range modules {
		lic := License{Module: m.path, Version: m.version}
		// LICENSE discovery: glob LICENSE* in the module directory, first
		// sorted match wins (modules name the file LICENSE, LICENSE.txt,
		// LICENSE.md, …). A module without one (the main module) is
		// recorded with an empty name and text; the page says "no license
		// file".
		matches, err := filepath.Glob(filepath.Join(m.dir, "LICENSE*"))
		if err != nil {
			return nil, fmt.Errorf("globbing %s: %w", m.dir, err)
		}
		sort.Strings(matches)
		if len(matches) > 0 {
			text, err := os.ReadFile(matches[0])
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", matches[0], err)
			}
			lic.LicenseName = licenseName(string(text))
			lic.Text = string(text)
		}
		licenses = append(licenses, lic)
	}

	stdlib, err := stdlibLicense()
	if err != nil {
		return nil, err
	}
	licenses = append(licenses, stdlib)

	vendors, err := vendorLicenses(root)
	if err != nil {
		return nil, err
	}
	licenses = append(licenses, vendors...)
	return licenses, nil
}

// stdlibLicense is the Go standard library entry (§9): the toolchain's
// own LICENSE file (BSD-3-Clause), versioned with the runtime that builds
// the binary.
func stdlibLicense() (License, error) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return License{}, fmt.Errorf("go env GOROOT: %w", err)
	}
	path := filepath.Join(strings.TrimSpace(string(out)), "LICENSE")
	text, err := os.ReadFile(path)
	if err != nil {
		return License{}, fmt.Errorf("reading %s: %w", path, err)
	}
	return License{
		Module:      "Go standard library",
		Version:     runtime.Version(),
		LicenseName: "BSD-3-Clause",
		Text:        string(text),
	}, nil
}

// vendorLicenses returns one entry per web/static/vendor/*/LICENSE file,
// sorted by directory. The display name and version come from
// vendorNames; unknown directories fall back to the directory name.
func vendorLicenses(root string) ([]License, error) {
	matches, err := filepath.Glob(filepath.Join(root, "web", "static", "vendor", "*", "LICENSE"))
	if err != nil {
		return nil, fmt.Errorf("globbing vendor licenses: %w", err)
	}
	sort.Strings(matches)
	var licenses []License
	for _, match := range matches {
		dir := filepath.Base(filepath.Dir(match))
		name, version := dir, ""
		if v, ok := vendorNames[dir]; ok {
			name, version = v[0], v[1]
		}
		text, err := os.ReadFile(match)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", match, err)
		}
		licenses = append(licenses, License{
			Module:      name,
			Version:     version,
			LicenseName: licenseName(string(text)),
			Text:        string(text),
		})
	}
	return licenses, nil
}

// licenseName derives a short license name from the first lines of a
// license file. The heuristics cover every license in the current
// dependency graph (verified against the real files); anything else falls
// back to the first non-empty line, capped at 80 chars.
func licenseName(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 20 {
		lines = lines[:20]
	}
	head := strings.Join(lines, "\n")
	switch {
	case strings.Contains(head, "Apache License"):
		if strings.Contains(head, "Version 2.0") {
			return "Apache-2.0"
		}
		return "Apache"
	case strings.Contains(head, "GNU GENERAL PUBLIC LICENSE"):
		return "GPL"
	case strings.Contains(head, "Mozilla Public License"):
		return "MPL-2.0"
	case strings.Contains(head, "MIT License"),
		strings.Contains(head, "Permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(head, "Redistribution and use in source and binary forms"):
		// The Go authors' and golang.org/x's BSD wording.
		return "BSD-3-Clause"
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 80 {
				line = line[:80]
			}
			return line
		}
	}
	return ""
}
