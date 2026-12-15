package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

// repoRoot is the repository root: the test runs in tools/genlicenses.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCollect(t *testing.T) {
	licenses, err := collect(repoRoot(t))
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	byModule := map[string]License{}
	for _, l := range licenses {
		byModule[l.Module] = l
	}

	// §10 smoke check 5 / §11 row 8: the binary's modules are listed.
	pgx, ok := byModule["github.com/jackc/pgx/v5"]
	if !ok {
		t.Error("licenses do not list github.com/jackc/pgx/v5")
	} else {
		if pgx.LicenseName != "MIT" {
			t.Errorf("pgx license name = %q, want MIT", pgx.LicenseName)
		}
		if pgx.Version == "" {
			t.Error("pgx version is empty")
		}
		if pgx.Text == "" {
			t.Error("pgx license text is empty")
		}
	}
	if _, ok := byModule["SortableJS"]; !ok {
		t.Error("licenses do not list SortableJS")
	}
	std, ok := byModule["Go standard library"]
	if !ok {
		t.Error("licenses do not list the Go standard library")
	} else if std.Text == "" {
		t.Error("standard library license text is empty")
	}
	// The main module is listed too (§11 row 8: every module of the
	// binary) with its own LICENSE.
	main, ok := byModule["github.com/sigurs/home-dashboard"]
	if !ok {
		t.Error("licenses do not list the main module")
	} else if main.LicenseName != "Apache-2.0" || main.Text == "" {
		t.Errorf("main module license name = %q, want Apache-2.0 with text", main.LicenseName)
	}

	// The module block is sorted by path (the stdlib and vendor entries
	// follow it, so only the block up to the stdlib is checked).
	end := len(licenses)
	for i, l := range licenses {
		if l.Module == "Go standard library" {
			end = i
			break
		}
	}
	for i := 1; i < end; i++ {
		if licenses[i-1].Module > licenses[i].Module {
			t.Errorf("modules not sorted: %s before %s", licenses[i-1].Module, licenses[i].Module)
		}
	}
}

func TestCollectDeterministic(t *testing.T) {
	root := repoRoot(t)
	first, err := collect(root)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	second, err := collect(root)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	a, err := json.MarshalIndent(first, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(second, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("two collect runs produced different output")
	}
}
