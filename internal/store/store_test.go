package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testDatabaseURL is set by the compose test profile; without it the
// integration tests skip so a plain `go test` stays usable.
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("DATABASE_URL")
	if u == "" {
		t.Skip("DATABASE_URL not set; run via ./build.sh test")
	}
	return u
}

// newDatabase creates a uniquely named throwaway database on the test server
// so every run migrates a genuinely fresh schema, whatever state the
// db-data volume is in. The cleanup drops it.
func newDatabase(t *testing.T, ctx context.Context, dbURL string) string {
	t.Helper()

	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	// Connect to the server's default database as an admin to create the
	// throwaway one. The pid keeps concurrent runs apart.
	adminURL := *u
	adminURL.Path = "/postgres"
	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	name := fmt.Sprintf("home_dashboard_test_%d", os.Getpid())
	// Drop first so a database orphaned by a crashed earlier run doesn't block this one.
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
		admin.Close(ctx)
		t.Fatalf("drop database: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close(ctx)
		t.Fatalf("create database: %v", err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatalf("admin close: %v", err)
	}

	testURL := *u
	testURL.Path = "/" + name
	t.Cleanup(func() {
		// Best effort: the throwaway database is disposable either way.
		cleanup, err := pgx.Connect(context.Background(), adminURL.String())
		if err == nil {
			cleanup.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name)
			cleanup.Close(context.Background())
		}
	})
	return testURL.String()
}

func TestMigrateFreshAndIdempotent(t *testing.T) {
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))

	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer pool.Close()

	// Fresh database: everything lands, version is the highest migration.
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	tables := []string{"shortlinks", "bookmark_groups", "bookmarks", "check_results",
		"wan_samples", "electricity_prices", "devices", "todos", "checks", "link_icons", "schema_migrations"}
	for _, table := range tables {
		var n int
		err := pool.QueryRow(ctx,
			`SELECT count(*) FROM information_schema.tables WHERE table_name = $1`, table).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing after Migrate (n=%d, err=%v)", table, n, err)
		}
	}
	// Migration 002 added devices.address for the new-devices panel;
	// 003 added the todos table; 004 added the checks table.
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.columns WHERE table_name = 'devices' AND column_name = 'address'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Error("devices.address column missing after Migrate")
	}
	if v := migrationVersion(t, ctx, pool); v != 6 {
		t.Errorf("version after first Migrate = %d, want 6", v)
	}

	// Second run: nothing changes.
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if v := migrationVersion(t, ctx, pool); v != 6 {
		t.Errorf("version after second Migrate = %d, want 6 (idempotent)", v)
	}
}

// TestMigrateChecksOnExistingDatabase: a database migrated by pre-checks
// code (everything up to 003, no checks table) gains the table on the next
// Migrate — the owner's upgrade path.
func TestMigrateChecksOnExistingDatabase(t *testing.T) {
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))

	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Rewind to the pre-004 state: drop the table, 005's result columns and
	// 006's table, and forget the versions.
	if _, err := pool.Exec(ctx, `DROP TABLE checks, link_icons`); err != nil {
		t.Fatalf("drop checks: %v", err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE check_results DROP COLUMN cpu_pct, DROP COLUMN mem_pct,
		DROP COLUMN disk_pct, DROP COLUMN disk_name, DROP COLUMN disk_detail, DROP COLUMN metrics_error`); err != nil {
		t.Fatalf("drop metric columns: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version >= 4`); err != nil {
		t.Fatalf("forget version 4: %v", err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate on the existing database: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables WHERE table_name = 'checks'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Error("checks table missing after Migrate on an existing database")
	}
	if v := migrationVersion(t, ctx, pool); v != 6 {
		t.Errorf("version after Migrate = %d, want 6", v)
	}
}

func TestMigrateRollsBackFailure(t *testing.T) {
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))

	// Sabotage: pre-create a devices table with the wrong shape so the
	// migration fails partway through its transaction.
	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `CREATE TABLE devices (wrong_shape int)`); err != nil {
		t.Fatalf("sabotage: %v", err)
	}

	if err := Migrate(ctx, pool); err == nil {
		t.Fatal("Migrate succeeded on a broken schema, want an error")
	}
	// The failed migration rolled back: no version recorded and no table
	// created by it survived.
	if v := migrationVersion(t, ctx, pool); v != 0 {
		t.Errorf("version after failed Migrate = %d, want 0", v)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables WHERE table_name = 'shortlinks'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("shortlinks survived a rolled-back migration")
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))

	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Offsets are relative to now() at run time, never wall-clock times of
	// day (PLAN.md §0). "old" rows are just outside each limit, "new" rows
	// just inside it.
	oldCheck := time.Now().Add(-8 * 24 * time.Hour)
	newCheck := time.Now().Add(-6 * 24 * time.Hour)
	oldPrice := time.Now().Add(-91 * 24 * time.Hour)
	newPrice := time.Now().Add(-89 * 24 * time.Hour)
	oldDevice := time.Now().Add(-400 * 24 * time.Hour)

	_, err = pool.Exec(ctx, `
		INSERT INTO check_results (check_name, checked_at, ok) VALUES
			('old', $1, true), ('new', $2, true)`, oldCheck, newCheck)
	if _, err = pool.Exec(ctx, `
		INSERT INTO wan_samples (sampled_at, rx_bps, tx_bps) VALUES
			($1, 1, 2), ($2, 3, 4)`, oldCheck, newCheck); err != nil {
		t.Fatalf("insert wan_samples: %v", err)
	}
	if _, err = pool.Exec(ctx, `
		INSERT INTO electricity_prices (starts_at, price_eur_mwh_novat) VALUES
			($1, 1.0), ($2, 2.0)`, oldPrice, newPrice); err != nil {
		t.Fatalf("insert electricity_prices: %v", err)
	}
	if _, err = pool.Exec(ctx, `
		INSERT INTO devices (mac, first_seen, last_seen) VALUES ('aa:bb', $1, $1)`,
		oldDevice); err != nil {
		t.Fatalf("insert devices: %v", err)
	}

	if err := Purge(ctx, pool); err != nil {
		t.Fatalf("Purge: %v", err)
	}

	counts := []struct {
		table string
		want  int
	}{
		{"check_results", 1},      // only "new"
		{"wan_samples", 1},        // only "new"
		{"electricity_prices", 1}, // only "new"
		{"devices", 1},            // never deleted
	}
	for _, c := range counts {
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM `+c.table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != c.want {
			t.Errorf("%s: %d rows after Purge, want %d", c.table, n, c.want)
		}
	}
}

func migrationVersion(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var v int
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		t.Fatalf("reading version: %v", err)
	}
	return v
}
