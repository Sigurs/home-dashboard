package store

import (
	"context"
	"testing"
	"time"
)

// The chart-history queries (phase 7) run against a real Postgres via the
// throwaway-database pattern of store_test.go; without DATABASE_URL they
// skip.

func TestWanSamplesSince(t *testing.T) {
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

	now := time.Now().Truncate(time.Minute)
	inWindow := []time.Time{now.Add(-3 * time.Minute), now.Add(-time.Minute), now}
	all := append(append([]time.Time{}, inWindow...), now.Add(-25*time.Hour))
	for _, at := range all {
		if _, err := pool.Exec(ctx,
			`INSERT INTO wan_samples (sampled_at, rx_bps, tx_bps) VALUES ($1, 1, 2)`, at); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	got, err := WanSamplesSince(ctx, pool, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("WanSamplesSince: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("WanSamplesSince returned %d rows, want the 3 inside the window", len(got))
	}
	// Oldest first, exactly the requested window.
	for i, s := range got {
		if !s.At.Equal(inWindow[i]) {
			t.Errorf("row %d at %v, want %v (oldest first, window only)", i, s.At, inWindow[i])
		}
	}
}

func TestRecentCheckLatencies(t *testing.T) {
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

	now := time.Now()
	insert := func(name string, at time.Time, ms int) {
		t.Helper()
		if err := InsertCheckResult(ctx, pool, CheckResult{
			Name: name, CheckedAt: at, OK: true, LatencyMS: ms,
		}); err != nil {
			t.Fatalf("insert %s: %v", name, err)
		}
	}
	// "web" has more rows in the window than the limit: the newest 5 win.
	for i := 1; i <= 8; i++ {
		insert("web", now.Add(-time.Duration(i)*time.Minute), i*10)
	}
	// "old" has only rows outside the window.
	insert("old", now.Add(-48*time.Hour), 99)

	got, err := RecentCheckLatencies(ctx, pool, now.Add(-24*time.Hour), 5)
	if err != nil {
		t.Fatalf("RecentCheckLatencies: %v", err)
	}
	if _, ok := got["old"]; ok {
		t.Errorf("check without rows in the window is present: %v", got["old"])
	}
	web := got["web"]
	// Newest 5 (latencies 10..50), re-ordered oldest first: 50..10.
	want := []int{50, 40, 30, 20, 10}
	if len(web) != len(want) {
		t.Fatalf("web latencies = %v, want %v", web, want)
	}
	for i := range want {
		if web[i] != want[i] {
			t.Fatalf("web latencies = %v, want %v (oldest first)", web, want)
		}
	}
}
