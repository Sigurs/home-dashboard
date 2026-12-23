package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
)

// TestMigrateMetricsOnExistingDatabase: the owner's upgrade path from a
// version 4 database that already holds a check and a result.
func TestMigrateMetricsOnExistingDatabase(t *testing.T) {
	ctx, pool := newCheckDB(t)
	// Rewind to version 4: drop what 005 and 006 add and forget their versions.
	for _, sql := range []string{
		`ALTER TABLE checks DROP COLUMN snmp_enabled, DROP COLUMN snmp_host`,
		`ALTER TABLE check_results DROP COLUMN cpu_pct, DROP COLUMN mem_pct, DROP COLUMN disk_pct,
			DROP COLUMN disk_name, DROP COLUMN disk_detail, DROP COLUMN metrics_error`,
		`DROP TABLE link_icons`,
		`DELETE FROM schema_migrations WHERE version >= 5`,
		`INSERT INTO checks (name, type, target) VALUES ('NAS', 'tcp', 'nas.lan:22')`,
		`INSERT INTO check_results (check_name, checked_at, ok, latency_ms, detail)
			VALUES ('NAS', now(), true, 12, 'ok')`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	checks, err := ListChecks(ctx, pool)
	if err != nil || len(checks) != 1 {
		t.Fatalf("checks = %+v, err %v", checks, err)
	}
	if c := checks[0]; c.Name != "NAS" || c.Target != "nas.lan:22" || c.SNMPEnabled || c.SNMPHost != "" {
		t.Errorf("check after upgrade = %+v, want it unchanged with SNMP off", c)
	}
	latest, err := LatestCheckResults(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if r := latest["NAS"]; !r.OK || r.LatencyMS != 12 || r.CPUPct != nil || r.MetricsError != "" {
		t.Errorf("result after upgrade = %+v, want it unchanged without metrics", r)
	}
}

func TestCheckSNMPSettings(t *testing.T) {
	ctx, pool := newCheckDB(t)

	// Off unless asked for.
	c, err := CreateCheck(ctx, pool, httpCheck("web", "https://web.example.com"))
	if err != nil || c.SNMPEnabled || c.SNMPHost != "" {
		t.Fatalf("new check = %+v, err %v; want SNMP off", c, err)
	}

	set := func(enabled bool, host string) error {
		c.SNMPEnabled, c.SNMPHost = enabled, host
		return UpdateCheck(ctx, pool, c.ID, c)
	}
	want := func(enabled bool, host string) {
		t.Helper()
		checks, err := ListChecks(ctx, pool)
		if err != nil || checks[0].SNMPEnabled != enabled || checks[0].SNMPHost != host {
			t.Errorf("stored = %+v, err %v; want SNMP %v on %q", checks, err, enabled, host)
		}
	}
	// On, off (the host stays) and on again. The host is trimmed.
	for _, enabled := range []bool{true, false, true} {
		if err := set(enabled, " nas.lan:1161 "); err != nil {
			t.Fatal(err)
		}
		want(enabled, "nas.lan:1161")
	}
	// Rejected changes store nothing.
	for _, bad := range []struct {
		enabled bool
		host    string
	}{{true, ""}, {true, "  "}, {true, "http://nas.lan/"}, {false, "nas.lan:99999"}} {
		if err := set(bad.enabled, bad.host); !errors.Is(err, ErrInvalidEntry) {
			t.Errorf("%+v: err = %v, want ErrInvalidEntry", bad, err)
		}
		if _, err := CreateCheck(ctx, pool, Check{Name: "bad", Type: "tcp", Target: "a:1",
			SNMPEnabled: bad.enabled, SNMPHost: bad.host}); !errors.Is(err, ErrInvalidEntry) {
			t.Errorf("create %+v: err = %v, want ErrInvalidEntry", bad, err)
		}
	}
	want(true, "nas.lan:1161")

	created, err := CreateCheck(ctx, pool, Check{Name: "nas", Type: "tcp", Target: "nas.lan:22",
		SNMPEnabled: true, SNMPHost: "nas.lan"})
	if err != nil || !created.SNMPEnabled || created.SNMPHost != "nas.lan" {
		t.Errorf("created = %+v, err %v", created, err)
	}

	if err := SeedChecks(ctx, pool, []config.Check{{Name: "seeded", Type: "tcp", Target: "a:1",
		Interval: "30s", Timeout: "5s", SNMPEnabled: true, SNMPHost: "a"}}); err != nil {
		t.Fatal(err)
	}
	checks, _ := ListChecks(ctx, pool)
	if s := checks[len(checks)-1]; s.Name != "seeded" || !s.SNMPEnabled || s.SNMPHost != "a" {
		t.Errorf("seeded = %+v", s)
	}
}

func TestCheckResultMetrics(t *testing.T) {
	ctx, pool := newCheckDB(t)
	pct := func(n int) *int { return &n }
	now := time.Now()
	for _, r := range []CheckResult{
		{Name: "full", CPUPct: pct(0), MemPct: pct(43), DiskPct: pct(81), DiskName: "/data", DiskDetail: "/data 81%, / 43%"},
		{Name: "failed", MetricsError: "request timeout"},
		{Name: "none"},
	} {
		r.CheckedAt, r.OK = now, true
		if err := InsertCheckResult(context.Background(), pool, r); err != nil {
			t.Fatal(err)
		}
	}
	latest, err := LatestCheckResults(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	full := latest["full"]
	if full.CPUPct == nil || *full.CPUPct != 0 || *full.MemPct != 43 || *full.DiskPct != 81 ||
		full.DiskName != "/data" || full.DiskDetail != "/data 81%, / 43%" || full.MetricsError != "" {
		t.Errorf("full = %+v", full)
	}
	if r := latest["failed"]; r.MetricsError != "request timeout" || r.CPUPct != nil {
		t.Errorf("failed = %+v", r)
	}
	if r := latest["none"]; r.MetricsError != "" || r.CPUPct != nil || r.DiskName != "" {
		t.Errorf("none = %+v", r)
	}
}
