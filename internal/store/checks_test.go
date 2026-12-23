package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
)

// Database tests for the checks table: CRUD, validation, reorder, history
// preservation and config seeding. Same pattern as the todos tests: a
// throwaway database per test, skipped without DATABASE_URL (run via
// ./build.sh test).

func newCheckDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))
	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return ctx, pool
}

// httpCheck is a valid check definition for the tests (no interval/timeout:
// the create path applies the defaults).
func httpCheck(name, target string) Check {
	return Check{Name: name, Type: "http", Target: target}
}

func TestCheckCRUDAndValidation(t *testing.T) {
	ctx, pool := newCheckDB(t)

	// Create appends at the end of the list and applies the scheduling
	// defaults for an absent interval/timeout.
	first, err := CreateCheck(ctx, pool, httpCheck("web", "https://web.example.com"))
	if err != nil {
		t.Fatalf("CreateCheck: %v", err)
	}
	if first.Position != 0 || first.Interval != "30s" || first.Timeout != "5s" {
		t.Errorf("first check = %+v, want position 0 with the 30s/5s defaults", first)
	}
	second, err := CreateCheck(ctx, pool, Check{
		Name: "router", Type: "tcp", Target: "192.168.88.1:443",
		Interval: "60s", Timeout: "2s", Group: "infra", ExpectStatus: 0,
	})
	if err != nil {
		t.Fatalf("CreateCheck: %v", err)
	}
	if second.Position != 1 {
		t.Errorf("second check position = %d, want 1 (append)", second.Position)
	}

	// Update changes the definition but not the position.
	if err := UpdateCheck(ctx, pool, first.ID, Check{
		Name: "web", Type: "http", Target: "https://web2.example.com",
		Interval: "10s", Timeout: "1s",
	}); err != nil {
		t.Fatalf("UpdateCheck: %v", err)
	}
	checks, err := ListChecks(ctx, pool)
	if err != nil {
		t.Fatalf("ListChecks: %v", err)
	}
	if len(checks) != 2 {
		t.Fatalf("ListChecks returned %d checks, want 2", len(checks))
	}
	if checks[0].Target != "https://web2.example.com" || checks[0].Position != 0 ||
		checks[0].Interval != "10s" {
		t.Errorf("updated check = %+v", checks[0])
	}
	if checks[1].Group != "infra" || checks[1].Target != "192.168.88.1:443" {
		t.Errorf("untouched check = %+v", checks[1])
	}

	// Delete removes the row.
	if err := DeleteCheck(ctx, pool, second.ID); err != nil {
		t.Fatalf("DeleteCheck: %v", err)
	}
	checks, _ = ListChecks(ctx, pool)
	if len(checks) != 1 {
		t.Errorf("after delete: %d checks, want 1", len(checks))
	}

	// Validation: every bad input is an ErrInvalidEntry and writes nothing.
	long := string(make([]rune, 101))
	bad := []Check{
		{Name: "", Type: "http", Target: "https://ok.example.com"},
		{Name: "   ", Type: "http", Target: "https://ok.example.com"},
		{Name: long, Type: "http", Target: "https://ok.example.com"},
		{Name: "bad type", Type: "icmp", Target: "https://ok.example.com"},
		{Name: "script", Type: "http", Target: "javascript:alert(1)"},
		{Name: "no scheme", Type: "http", Target: "web.example.com"},
		{Name: "bare host", Type: "tcp", Target: "192.168.88.1"},
		{Name: "empty port", Type: "ssh", Target: "nas.lan:"},
		{Name: "bad interval", Type: "http", Target: "https://ok.example.com", Interval: "half a minute"},
		{Name: "bad timeout", Type: "http", Target: "https://ok.example.com", Timeout: "5x"},
		{Name: "zero interval", Type: "http", Target: "https://ok.example.com", Interval: "0s"},
		{Name: "unitless zero interval", Type: "http", Target: "https://ok.example.com", Interval: "0"},
		{Name: "negative interval", Type: "http", Target: "https://ok.example.com", Interval: "-5s"},
		{Name: "zero timeout", Type: "tcp", Target: "ok.example.com:80", Timeout: "0s"},
		{Name: "unitless zero timeout", Type: "tcp", Target: "ok.example.com:80", Timeout: "0"},
		{Name: "negative timeout", Type: "tcp", Target: "ok.example.com:80", Timeout: "-1s"},
		{Name: "low status", Type: "http", Target: "https://ok.example.com", ExpectStatus: 99},
		{Name: "high status", Type: "http", Target: "https://ok.example.com", ExpectStatus: 600},
	}
	for i, c := range bad {
		if _, err := CreateCheck(ctx, pool, c); !errors.Is(err, ErrInvalidEntry) {
			t.Errorf("bad case %d (%q): CreateCheck = %v, want ErrInvalidEntry", i, c.Name, err)
		}
		if err := UpdateCheck(ctx, pool, first.ID, c); !errors.Is(err, ErrInvalidEntry) {
			t.Errorf("bad case %d (%q): UpdateCheck = %v, want ErrInvalidEntry", i, c.Name, err)
		}
	}
	// An update with an empty interval/timeout gets the defaults instead of
	// failing (the create path's rule, applied consistently).
	if err := UpdateCheck(ctx, pool, first.ID, Check{
		Name: "web", Type: "http", Target: "https://web.example.com",
	}); err != nil {
		t.Errorf("UpdateCheck without interval/timeout: %v, want the defaults", err)
	}

	// A duplicate name (create and rename) is a friendly validation error
	// mapped from the unique constraint; nothing is written.
	if _, err := CreateCheck(ctx, pool, httpCheck("web", "https://dupe.example.com")); !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("duplicate create = %v, want ErrInvalidEntry", err)
	}
	// Rename an existing row (create one to rename — "router" was deleted
	// above) onto the taken name.
	extra, err := CreateCheck(ctx, pool, httpCheck("extra", "https://extra.example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateCheck(ctx, pool, extra.ID, httpCheck("web", "https://other.example.com")); !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("duplicate rename = %v, want ErrInvalidEntry", err)
	}
	checks, _ = ListChecks(ctx, pool)
	if len(checks) != 2 || checks[0].Name != "web" || checks[1].Name != "extra" {
		t.Errorf("validation wrote rows: %+v", checks)
	}
}

func TestCheckListOrder(t *testing.T) {
	ctx, pool := newCheckDB(t)

	a, _ := CreateCheck(ctx, pool, httpCheck("A", "https://a.example.com"))
	b, _ := CreateCheck(ctx, pool, httpCheck("B", "https://b.example.com"))
	c, _ := CreateCheck(ctx, pool, httpCheck("C", "https://c.example.com"))

	// The list follows position, not id: reverse the order and re-read.
	if err := ReorderChecks(ctx, pool, []int64{c.ID, a.ID, b.ID}); err != nil {
		t.Fatalf("ReorderChecks: %v", err)
	}
	checks, _ := ListChecks(ctx, pool)
	if len(checks) != 3 || checks[0].Name != "C" || checks[1].Name != "A" || checks[2].Name != "B" {
		t.Errorf("after reorder: %+v, want C, A, B", checks)
	}

	// A reorder naming an unknown id changes nothing (atomic).
	if err := ReorderChecks(ctx, pool, []int64{b.ID, 99999, a.ID}); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("ReorderChecks with unknown id = %v, want ErrInvalidEntry", err)
	}
	checks2, _ := ListChecks(ctx, pool)
	if len(checks2) != 3 || checks2[0].Name != "C" {
		t.Errorf("failed reorder changed data: %+v", checks2)
	}
}

func TestCheckDeleteKeepsHistory(t *testing.T) {
	ctx, pool := newCheckDB(t)

	c, err := CreateCheck(ctx, pool, httpCheck("dashboard", "https://home.example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if err := InsertCheckResult(ctx, pool, CheckResult{Name: "dashboard", OK: true, LatencyMS: 12}); err != nil {
		t.Fatal(err)
	}

	if err := DeleteCheck(ctx, pool, c.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM check_results WHERE check_name = 'dashboard'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("delete removed %d history rows, want them kept for retention", n)
	}
}

func TestSeedChecks(t *testing.T) {
	ctx, pool := newCheckDB(t)

	// The owner's deployed shape: a single check named "Dashboard" with no
	// group. First startup seeds it with its configured values.
	cfgChecks := []config.Check{
		{Name: "Dashboard", Type: "http", Target: "https://home.lan", Interval: "30s", Timeout: "5s"},
	}
	if err := SeedChecks(ctx, pool, cfgChecks); err != nil {
		t.Fatalf("SeedChecks: %v", err)
	}
	checks, err := ListChecks(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 1 || checks[0].Name != "Dashboard" || checks[0].Group != "" ||
		checks[0].Target != "https://home.lan" || checks[0].Position != 0 {
		t.Fatalf("after seed: %+v", checks)
	}

	// Restart idempotency: seeding twice inserts nothing, and a row edited
	// in the UI is never overwritten by the config values.
	if err := UpdateCheck(ctx, pool, checks[0].ID, Check{
		Name: "Dashboard", Type: "http", Target: "https://home.lan:8443",
		Interval: "60s", Timeout: "5s",
	}); err != nil {
		t.Fatal(err)
	}
	if err := SeedChecks(ctx, pool, cfgChecks); err != nil {
		t.Fatalf("second SeedChecks: %v", err)
	}
	checks, _ = ListChecks(ctx, pool)
	if len(checks) != 1 || checks[0].Target != "https://home.lan:8443" || checks[0].Interval != "60s" {
		t.Errorf("re-seed overwrote the edited row: %+v", checks)
	}

	// A new config check is appended after the existing rows, in config
	// order; an existing name in between is skipped without disturbing
	// the order.
	more := []config.Check{
		{Name: "Dashboard", Type: "http", Target: "https://ignored.example.com", Interval: "30s", Timeout: "5s"},
		{Name: "NAS", Type: "ssh", Target: "nas.lan:22", Group: "servers", Interval: "30s", Timeout: "5s"},
		{Name: "Router", Type: "tcp", Target: "192.168.88.1:443", Interval: "60s", Timeout: "5s"},
	}
	if err := SeedChecks(ctx, pool, more); err != nil {
		t.Fatalf("seed with new names: %v", err)
	}
	checks, _ = ListChecks(ctx, pool)
	if len(checks) != 3 {
		t.Fatalf("after seeding new names: %d checks, want 3", len(checks))
	}
	if checks[0].Name != "Dashboard" || checks[0].Target != "https://home.lan:8443" {
		t.Errorf("existing row moved or overwritten: %+v", checks[0])
	}
	if checks[1].Name != "NAS" || checks[1].Position != 1 || checks[2].Name != "Router" || checks[2].Position != 2 {
		t.Errorf("new rows not appended in config order: %+v", checks[1:])
	}

	// A config file without a checks list seeds nothing.
	if err := SeedChecks(ctx, pool, nil); err != nil {
		t.Fatalf("empty seed: %v", err)
	}
	checks, _ = ListChecks(ctx, pool)
	if len(checks) != 3 {
		t.Errorf("empty seed changed the table: %d checks", len(checks))
	}
}

// The friendly duplicate-name message names the check (the spec scenario
// "duplicate name is rejected" wants the error to name it).
func TestCheckDuplicateNameMessage(t *testing.T) {
	ctx, pool := newCheckDB(t)

	if _, err := CreateCheck(ctx, pool, httpCheck("web", "https://web.example.com")); err != nil {
		t.Fatal(err)
	}
	_, err := CreateCheck(ctx, pool, httpCheck("web", "https://other.example.com"))
	if err == nil || !strings.Contains(err.Error(), "web") {
		t.Errorf("duplicate error = %v, want it to name the check", err)
	}
}
