package checks

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The database tests (uptime %, panel data, scheduler) run against a real
// Postgres — the compose test profile provides one via DATABASE_URL; the
// rest of this package's tests skip without it, mirroring the internal/links
// and internal/store test patterns.

var testPool *pgxpool.Pool

// requireDB skips a database test when no DATABASE_URL is set, so a plain
// `go test ./...` runs the package's unit tests instead of panicking on the
// nil pool.
func requireDB(t *testing.T) {
	t.Helper()
	if testPool == nil {
		t.Skip("DATABASE_URL not set; database tests run via ./build.sh test")
	}
}

func TestMain(m *testing.M) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL not set; the database tests skip (run via ./build.sh test)")
		os.Exit(m.Run())
	}
	ctx := context.Background()
	adminURL, cleanup, err := throwawayDatabase(ctx, dbURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "test setup:", err)
		os.Exit(1)
	}
	testPool, err = store.Connect(ctx, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		cleanup()
		os.Exit(1)
	}
	if err := store.Migrate(ctx, testPool); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		testPool.Close()
		cleanup()
		os.Exit(1)
	}
	code := m.Run()
	testPool.Close()
	cleanup()
	os.Exit(code)
}

// throwawayDatabase creates a uniquely named database on the test server so
// every run starts fresh whatever state the db-data volume is in. The
// returned URL points at it; cleanup drops it.
func throwawayDatabase(ctx context.Context, dbURL string) (string, func(), error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	adminURL := *u
	adminURL.Path = "/postgres"
	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		return "", nil, fmt.Errorf("admin connect: %w", err)
	}
	defer admin.Close(ctx)
	name := fmt.Sprintf("home_dashboard_checks_test_%d", os.Getpid())
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
		return "", nil, fmt.Errorf("drop database: %w", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		return "", nil, fmt.Errorf("create database: %w", err)
	}
	testURL := *u
	testURL.Path = "/" + name
	cleanup := func() {
		c, err := pgx.Connect(context.Background(), adminURL.String())
		if err == nil {
			c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name)
			c.Close(context.Background())
		}
	}
	return testURL.String(), cleanup, nil
}

// truncateResults empties check_results so tests stay independent.
func truncateResults(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), "TRUNCATE check_results"); err != nil {
		t.Fatalf("truncate check_results: %v", err)
	}
}

func countResults(t *testing.T, name string) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(),
		"SELECT count(*) FROM check_results WHERE check_name = $1", name).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", name, err)
	}
	return n
}

func TestUptimeAndPanelData(t *testing.T) {
	requireDB(t)
	truncateResults(t)
	ctx := context.Background()
	now := time.Now()

	insert := func(name string, at time.Time, ok bool, latencyMS int, detail string) {
		t.Helper()
		if err := store.InsertCheckResult(ctx, testPool, store.CheckResult{
			Name: name, CheckedAt: at, OK: ok, LatencyMS: latencyMS, Detail: detail,
		}); err != nil {
			t.Fatalf("insert %s: %v", name, err)
		}
	}
	// "web": four results inside the 24 h window, three ok → 75.0%.
	insert("web", now.Add(-10*time.Second), true, 12, "200 OK")
	insert("web", now.Add(-20*time.Second), true, 11, "200 OK")
	insert("web", now.Add(-30*time.Second), true, 13, "200 OK")
	insert("web", now.Add(-40*time.Second), false, 5000, "boom")
	// "old": only results outside the window — the panel still shows the
	// latest one, but the uptime is unknown.
	insert("old", now.Add(-48*time.Hour), true, 5, "ok")

	checks := []config.Check{
		{Name: "web", Type: "http", Target: "http://example.com", Interval: "30s", Timeout: "5s"},
		{Name: "old", Type: "tcp", Target: "example.com:80", Interval: "30s", Timeout: "5s"},
		{Name: "none", Type: "tcp", Target: "example.com:22", Group: "infra", Interval: "30s", Timeout: "5s", Private: true},
	}
	groups, err := PanelData(ctx, testPool, checks)
	if err != nil {
		t.Fatalf("PanelData: %v", err)
	}
	if len(groups) != 2 || groups[0].Name != "" || groups[1].Name != "infra" {
		t.Fatalf("groups = %+v, want ungrouped first then infra", groups)
	}

	web := groups[0].Checks[0]
	if web.UptimeText != "75.0%" {
		t.Errorf("web uptime = %q, want 75.0%%", web.UptimeText)
	}
	if web.LatencyText != "12 ms" {
		t.Errorf("web latency = %q, want the latest result's 12 ms", web.LatencyText)
	}
	if web.Status != StatusUp {
		t.Errorf("web status = %q, want up", web.Status)
	}

	old := groups[0].Checks[1]
	if old.UptimeText != "—" {
		t.Errorf("old uptime = %q, want — (no results in 24 h)", old.UptimeText)
	}
	if old.LatencyText != "5 ms" || old.Status != StatusUp {
		t.Errorf("old = %+v, want the latest result shown as up", old)
	}

	none := groups[1].Checks[0]
	if none.Status != StatusUnknown || none.LatencyText != "—" || none.UptimeText != "—" {
		t.Errorf("none = %+v, want unknown with empty metrics", none)
	}
	// The per-check privacy flag reaches the rendered row.
	if !none.Private || web.Private {
		t.Errorf("private = none %v / web %v, want only the configured check private", none.Private, web.Private)
	}

	// Sparklines (§6): "web" has four results in the window → a sparkline;
	// "old" has none inside it and "none" has no rows at all → no sparkline.
	if web.Sparkline == "" {
		t.Errorf("web has no sparkline, want one for its 4 recent results")
	}
	if old.Sparkline != "" || none.Sparkline != "" {
		t.Errorf("sparklines = old %q / none %q, want both empty", old.Sparkline, none.Sparkline)
	}
}

func TestSchedulerRunsAndStopsOnCancel(t *testing.T) {
	requireDB(t)
	truncateResults(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	checks := []config.Check{
		{Name: "a", Type: "http", Target: srv.URL, Interval: "50ms", Timeout: "1s"},
		{Name: "b", Type: "http", Target: srv.URL, Interval: "70ms", Timeout: "1s"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	Start(ctx, testPool, checks)

	// Let both goroutines tick a few times…
	time.Sleep(300 * time.Millisecond)
	a1, b1 := countResults(t, "a"), countResults(t, "b")
	if a1 == 0 || b1 == 0 {
		t.Fatalf("after 300ms: a = %d, b = %d results, want both > 0", a1, b1)
	}

	// …then cancelling the shared context must stop them all (§6). A run
	// that was already in flight when cancel() landed may still commit its
	// result shortly after (the insert started with a live context), so
	// wait for the counts to settle before asserting that nothing new
	// arrives — a fixed sleep flaked under parallel -race load.
	cancel()
	settled := func(name string) int {
		last := countResults(t, name)
		for i := 0; i < 20; i++ {
			time.Sleep(50 * time.Millisecond)
			n := countResults(t, name)
			if n == last {
				return n
			}
			last = n
		}
		return last
	}
	a2, b2 := settled("a"), settled("b")
	time.Sleep(300 * time.Millisecond)
	if a3, b3 := countResults(t, "a"), countResults(t, "b"); a3 != a2 || b3 != b2 {
		t.Errorf("after cancel: a grew %d→%d, b grew %d→%d, want no new results", a2, a3, b2, b3)
	}
}
