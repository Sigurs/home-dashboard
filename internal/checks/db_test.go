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

// The database tests (uptime %, panel data, scheduler reconciler) run
// against a real Postgres — the compose test profile provides one via
// DATABASE_URL; the rest of this package's tests skip without it, mirroring
// the internal/links and internal/store test patterns.

var (
	testPool *pgxpool.Pool
	testMux  *http.ServeMux
)

// reload is the scheduler's signal channel, shared by every test in the run
// (each test signals after its own mutations; the channel coalesces).
var reload = make(chan struct{}, 1)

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
	// Shorten the reconciler's safety ticker so the convergence test
	// observes a tick without waiting a minute. Tests are not parallel, so
	// the whole run shares the short interval.
	safetyReconcileInterval = 200 * time.Millisecond
	// Wire the management routes the way cmd/dashboard/main.go does, so the
	// handler tests see the full mux. The scheduler is not started here:
	// each scheduler test runs its own reconciler on its own context, which
	// is also how the cancel path gets observed.
	testMux = http.NewServeMux()
	Register(testMux, testPool, reload)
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

// resetChecks empties the check tables so tests stay independent: the
// scheduler tests own the checks table for their run, the panel tests rely
// on history keyed by check name.
func resetChecks(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(),
		"TRUNCATE checks, check_results RESTART IDENTITY"); err != nil {
		t.Fatalf("truncate checks: %v", err)
	}
}

// signal tells the reconciler the stored list changed — the same
// non-blocking send the CRUD handlers make.
func signal() {
	select {
	case reload <- struct{}{}:
	default:
	}
}

// startReconciler runs a reconciler on a fresh context and returns the
// context's cancel function; tests cancel it to observe the shutdown path.
func startReconciler(t *testing.T) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	Start(ctx, testPool, reload, config.SNMP{})
	return cancel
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

// settled waits for a check's result count to stop growing (a run that was
// already in flight may still commit its row), then returns the stable
// count. Each wait is longer than the tests' check intervals (50 and 70 ms),
// so the pause between two runs of a live check does not look settled.
func settled(t *testing.T, name string) int {
	t.Helper()
	last := countResults(t, name)
	for i := 0; i < 40; i++ {
		time.Sleep(100 * time.Millisecond)
		n := countResults(t, name)
		if n == last {
			return n
		}
		last = n
	}
	return last
}

// waitFor polls cond until true or ~2 s pass, failing the test with the
// given description.
func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func TestUptimeAndPanelData(t *testing.T) {
	requireDB(t)
	resetChecks(t)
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

	// The definitions live in the checks table now; history keeps rendering
	// through it, keyed by name.
	mustCreate := func(c store.Check) {
		t.Helper()
		if _, err := store.CreateCheck(ctx, testPool, c); err != nil {
			t.Fatalf("CreateCheck %q: %v", c.Name, err)
		}
	}
	mustCreate(store.Check{Name: "web", Type: "http", Target: "http://example.com", Interval: "30s", Timeout: "5s"})
	mustCreate(store.Check{Name: "old", Type: "tcp", Target: "example.com:80", Interval: "30s", Timeout: "5s"})
	mustCreate(store.Check{Name: "none", Type: "tcp", Target: "example.com:22", Group: "infra", Interval: "30s", Timeout: "5s", Private: true})

	groups, err := PanelData(ctx, testPool)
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
	// The stored definition reaches the rendered row (the edit form's
	// pre-filled values).
	if web.ID == 0 || web.Type != "http" || web.Target != "http://example.com" ||
		web.Interval != "30s" || web.Timeout != "5s" {
		t.Errorf("web row lost its definition: %+v", web)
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

// TestPanelDegradesOnBrokenChecksTable: a failed check-list read is an
// error for the caller — the index falls back to UnknownPanel with the
// config's checks — and the degradation path itself renders unknown dots.
func TestPanelDegradesOnBrokenChecksTable(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()

	if _, err := testPool.Exec(ctx, `ALTER TABLE checks RENAME TO checks_gone`); err != nil {
		t.Fatalf("hide checks: %v", err)
	}
	defer func() {
		if _, err := testPool.Exec(ctx, `ALTER TABLE checks_gone RENAME TO checks`); err != nil {
			t.Errorf("restore checks: %v", err)
		}
	}()

	if _, err := PanelData(ctx, testPool); err == nil {
		t.Error("PanelData with a broken checks table = nil error, want one (the caller degrades to UnknownPanel)")
	}
	groups := UnknownPanel([]config.Check{
		{Name: "cfg", Type: "tcp", Target: "db:5432", Interval: "30s", Timeout: "5s"},
	})
	if len(groups) != 1 || groups[0].Checks[0].Name != "cfg" ||
		groups[0].Checks[0].Status != StatusUnknown {
		t.Errorf("UnknownPanel = %+v, want the config's checks as unknown dots", groups)
	}
}

func TestSchedulerRunsAndStopsOnCancel(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx := context.Background()
	for _, c := range []store.Check{
		{Name: "a", Type: "http", Target: srv.URL, Interval: "50ms", Timeout: "1s"},
		{Name: "b", Type: "http", Target: srv.URL, Interval: "70ms", Timeout: "1s"},
	} {
		if _, err := store.CreateCheck(ctx, testPool, c); err != nil {
			t.Fatal(err)
		}
	}
	cancel := startReconciler(t)
	signal()

	// Let both checks tick a few times…
	waitFor(t, func() bool { return countResults(t, "a") > 0 && countResults(t, "b") > 0 },
		"both checks to produce results")

	// …then cancelling the reconciler's context must stop them all (§6). A
	// run that was already in flight when cancel() landed may still commit
	// its result shortly after (the insert started with a live context), so
	// wait for the counts to settle before asserting that nothing new
	// arrives.
	cancel()
	a2, b2 := settled(t, "a"), settled(t, "b")
	time.Sleep(300 * time.Millisecond)
	if a3, b3 := countResults(t, "a"), countResults(t, "b"); a3 != a2 || b3 != b2 {
		t.Errorf("after cancel: a grew %d→%d, b grew %d→%d, want no new results", a2, a3, b2, b3)
	}
}

// TestSchedulerAddEditDelete exercises the reconciler's diff against the
// stored list: a check created via the store starts running without a
// restart, an edited definition takes effect, a deleted check stops — all
// driven by the reload signal.
func TestSchedulerAddEditDelete(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Created after Start: the signal makes the reconciler pick it up, and
	// it fires immediately.
	created, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "new", Type: "http", Target: srv.URL, Interval: "50ms", Timeout: "1s",
	})
	if err != nil {
		t.Fatal(err)
	}
	startReconciler(t)
	signal()
	waitFor(t, func() bool { return countResults(t, "new") > 0 }, "created check to start running")

	// Edited: the interval drops from 50 ms to 10 s, so after the signal the
	// count must stop growing (the goroutine restarted with the new
	// definition).
	if err := store.UpdateCheck(ctx, testPool, created.ID, store.Check{
		Name: "new", Type: "http", Target: srv.URL, Interval: "10s", Timeout: "1s",
	}); err != nil {
		t.Fatal(err)
	}
	signal()
	slow := settled(t, "new")
	time.Sleep(300 * time.Millisecond)
	if n := countResults(t, "new"); n > slow+1 {
		t.Errorf("edited check: %d results 300ms after the 50ms→10s edit, want the new interval to take effect (settled at %d)", n, slow)
	}

	// A second check: deleting it must stop its rows while the edited one
	// keeps running on its (now slow) interval.
	removed, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "gone", Type: "http", Target: srv.URL, Interval: "50ms", Timeout: "1s",
	})
	if err != nil {
		t.Fatal(err)
	}
	signal()
	waitFor(t, func() bool { return countResults(t, "gone") > 0 }, "second check to start")

	if err := store.DeleteCheck(ctx, testPool, removed.ID); err != nil {
		t.Fatal(err)
	}
	signal()
	// The reconciler cancels the check's goroutine asynchronously, and a
	// run already in flight when the delete landed may still commit its
	// row — the same in-flight tolerance the cancel test above documents.
	// Give the reconciler a moment and settle first; the baseline is the
	// settled count, not the pre-delete one. A check that never stopped
	// would add ~6 rows on its 50 ms interval during the window below, so
	// the assertion still catches it.
	time.Sleep(250 * time.Millisecond)
	stopped := settled(t, "gone")
	time.Sleep(300 * time.Millisecond)
	if n := countResults(t, "gone"); n != stopped {
		t.Errorf("deleted check grew %d→%d results after settling, want it stopped", stopped, n)
	}
}

// TestSchedulerSkipsNonPositiveDurations: stored checks whose interval or
// timeout is zero or negative (the seeding does not validate) are not run and
// don't stop the server or the other checks; they can be corrected and
// deleted through the handlers.
func TestSchedulerSkipsNonPositiveDurations(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()

	target := lineServer(t, "")
	bad := []config.Check{
		{Name: "zero interval", Type: "tcp", Target: target, Interval: "0s", Timeout: "1s"},
		{Name: "negative interval", Type: "tcp", Target: target, Interval: "-5s", Timeout: "1s"},
		{Name: "zero timeout", Type: "tcp", Target: target, Interval: "50ms", Timeout: "0s"},
		{Name: "negative timeout", Type: "tcp", Target: target, Interval: "50ms", Timeout: "-1s"},
	}
	good := config.Check{Name: "good", Type: "tcp", Target: target, Interval: "50ms", Timeout: "1s"}
	if err := store.SeedChecks(ctx, testPool, append(bad, good)); err != nil {
		t.Fatal(err)
	}
	startReconciler(t)
	goodRuns := func(what string) {
		t.Helper()
		n := countResults(t, "good")
		waitFor(t, func() bool { return countResults(t, "good") > n+2 }, "the good check to run "+what)
	}
	goodRuns("next to the bad ones")

	groups, err := PanelData(ctx, testPool)
	if err != nil || len(groups) != 1 || len(groups[0].Checks) != len(bad)+1 {
		t.Fatalf("PanelData = %+v, %v, want every check in one group", groups, err)
	}
	for i, c := range bad {
		if n := countResults(t, c.Name); n != 0 {
			t.Errorf("%s: %d results, want none", c.Name, n)
		}
		row := groups[0].Checks[i]
		if row.Name != c.Name || row.Status != StatusUnknown || row.Interval != c.Interval || row.Timeout != c.Timeout {
			t.Errorf("%s: row %+v, want unknown with the stored values", c.Name, row)
		}
	}

	checkRedirect(t, "correction", postForm(t, fmt.Sprintf("/checks/%d", groups[0].Checks[0].ID), url.Values{
		"name": {bad[0].Name}, "type": {"tcp"}, "target": {target}, "interval": {"50ms"}, "timeout": {"1s"}}), false)
	waitFor(t, func() bool { return countResults(t, bad[0].Name) > 1 }, "the corrected check to run")

	checkRedirect(t, "delete", postForm(t, fmt.Sprintf("/checks/%d/delete", groups[0].Checks[1].ID), nil), false)
	stored, err := store.ListChecks(ctx, testPool)
	if err != nil || len(stored) != len(bad) {
		t.Errorf("after the delete: %d checks, %v, want %d", len(stored), err, len(bad))
	}
	goodRuns("after the delete")
}

// TestReconcilerSafetyTickerAndSignal: convergence without any signal — an
// external database edit (here: a direct INSERT bypassing the handlers) is
// picked up by the slow safety ticker; with a signal the reconcile happens
// immediately, long before the next tick could.
func TestReconcilerSafetyTickerAndSignal(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	// Safety ticker: a 1 s tick, a row appearing behind the reconciler's
	// back, and no signal at all.
	safetyReconcileInterval = time.Second
	defer func() { safetyReconcileInterval = 200 * time.Millisecond }()
	if _, err := testPool.Exec(ctx, `INSERT INTO checks (name, type, target, interval, timeout)
		VALUES ('sneaky', 'http', $1, '50ms', '1s')`, srv.URL); err != nil {
		t.Fatal(err)
	}
	startReconciler(t)
	waitFor(t, func() bool { return countResults(t, "sneaky") > 0 }, "safety ticker to converge without a signal")

	// Signal path: a slow check (10 s interval — one row from the immediate
	// fire, then silence for 10 s) appears with an explicit signal; its
	// first row must land well inside the second, proving the signal (not
	// the 1 s safety tick's luck) triggered the reconcile.
	if _, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "signaled", Type: "http", Target: srv.URL, Interval: "10s", Timeout: "1s",
	}); err != nil {
		t.Fatal(err)
	}
	signal()
	waitFor(t, func() bool { return countResults(t, "signaled") > 0 }, "reload signal to trigger an immediate reconcile")
}
