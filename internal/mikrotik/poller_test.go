package mikrotik

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The database tests run against a real Postgres — the compose test profile
// provides one via DATABASE_URL; the pure tests (rate maths, join, format)
// run everywhere, mirroring the internal/electricity test pattern.

var testPool *pgxpool.Pool

func requireDB(t *testing.T) {
	t.Helper()
	if testPool == nil {
		t.Skip("DATABASE_URL not set; database tests run via ./build.sh test")
	}
}

func TestMain(m *testing.M) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL not set; the mikrotik database tests skip")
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
// every run starts fresh whatever state the db-data volume is in.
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
	name := fmt.Sprintf("home_dashboard_mikrotik_test_%d", os.Getpid())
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

// truncateRouterTables empties wan_samples and devices so tests stay
// independent.
func truncateRouterTables(t *testing.T) {
	t.Helper()
	for _, table := range []string{"wan_samples", "devices"} {
		if _, err := testPool.Exec(context.Background(), "TRUNCATE "+table); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
}

// --- rate maths (pure) ------------------------------------------------------

func TestRateFrom(t *testing.T) {
	// 1 MB in 1 s = 8 Mbit/s.
	rx, tx, ok := rateFrom(0, 0, Counters{RxBytes: 1_000_000, TxBytes: 125_000}, time.Second)
	if !ok || rx != 8e6 || tx != 1e6 {
		t.Errorf("rateFrom = (%v, %v, %v), want (8e6, 1e6, true)", rx, tx, ok)
	}
	// A counter that went DOWN (reset/reboot): the sample is skipped.
	if _, _, ok := rateFrom(1_000_000, 0, Counters{RxBytes: 500, TxBytes: 0}, time.Second); ok {
		t.Error("counter reset produced a rate")
	}
	// Non-positive elapsed: skipped.
	if _, _, ok := rateFrom(0, 0, Counters{RxBytes: 100, TxBytes: 100}, 0); ok {
		t.Error("zero elapsed produced a rate")
	}
}

func TestPollerRetainsLastGoodRateOnReset(t *testing.T) {
	requireDB(t) // PollOnce writes devices; the pool must be real
	truncateRouterTables(t)
	// A counter reset must not overwrite the last good rate in memory
	// (§6, recorded choice): seed the poller with a baseline far above the
	// fixture's counters and a retained rate, poll, and check both.
	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)
	p := NewPoller(testPool, testCfg(srv.URL))
	p.mu.Lock()
	p.havePrev = true
	p.prevRx, p.prevTx = 1<<62, 1<<62
	p.prevTime = time.Now().Add(-time.Second)
	p.rx, p.tx, p.hasRate = 42e6, 7e6, true
	p.mu.Unlock()

	p.PollOnce(context.Background())

	s := p.Snapshot()
	if !s.hasRate || s.rx != 42e6 || s.tx != 7e6 {
		t.Errorf("retained rate lost: rx=%v tx=%v hasRate=%v", s.rx, s.tx, s.hasRate)
	}
	// The baseline updated, so the NEXT cycle computes a rate again.
	p.mu.Lock()
	havePrev, prevRx := p.havePrev, p.prevRx
	p.mu.Unlock()
	if !havePrev || prevRx >= 1<<62 {
		t.Error("baseline not updated after a skipped sample")
	}
}

// --- poller against the fixtures (database) ---------------------------------

func TestPollOnceRequestsOnlyDisplayedData(t *testing.T) {
	requireDB(t)
	truncateRouterTables(t)
	ctx := context.Background()

	var paths []string // PollOnce sends its requests one after another
	fixture := fixtures.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		fixture.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	p := NewPoller(testPool, testCfg(srv.URL))

	polled := func() bool {
		t.Helper()
		panel, err := PanelData(ctx, testPool, p)
		if err != nil {
			t.Fatal(err)
		}
		return panel.Polled
	}
	if polled() {
		t.Error("Polled is true before the first poll")
	}
	p.PollOnce(ctx)
	if !polled() {
		t.Error("Polled is false after a successful poll")
	}

	if len(paths) == 0 {
		t.Fatal("the poll sent no requests")
	}
	for _, path := range paths {
		if strings.HasPrefix(path, "/rest/system/") {
			t.Errorf("poll requested %s, which no panel shows", path)
		}
	}
}

func TestPollOnceWritesSampleAndDevices(t *testing.T) {
	requireDB(t)
	truncateRouterTables(t)
	ctx := context.Background()

	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)
	p := NewPoller(testPool, testCfg(srv.URL))

	// First cycle: baseline only, no rate yet.
	p.PollOnce(ctx)
	if s := p.Snapshot(); s.hasRate {
		t.Error("first cycle produced a rate; it should only set the baseline")
	}
	// Second cycle after a short gap: the counters have risen, so a rate
	// exists and a wan_samples row was written.
	time.Sleep(60 * time.Millisecond)
	p.PollOnce(ctx)

	s := p.Snapshot()
	if !s.hasRate {
		t.Fatal("second cycle produced no rate")
	}
	// The fixture moves 12500 rx bytes per ms = 100 Mbit/s; allow jitter.
	if s.rx < 80e6 || s.rx > 120e6 {
		t.Errorf("rx rate = %v bit/s, want ≈100e6", s.rx)
	}
	if s.publicIP != "203.0.113.42" {
		t.Errorf("public IP = %q", s.publicIP)
	}
	if len(s.clients) != 3 {
		t.Errorf("wifi clients = %d, want 3", len(s.clients))
	}

	// Exactly one wan_samples row, in the current minute bucket, with the
	// running-average rates.
	var sampledAt time.Time
	var rx, tx int64
	err := testPool.QueryRow(ctx,
		`SELECT sampled_at, rx_bps, tx_bps FROM wan_samples ORDER BY sampled_at DESC LIMIT 1`).
		Scan(&sampledAt, &rx, &tx)
	if err != nil {
		t.Fatalf("no wan_samples row: %v", err)
	}
	var n int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM wan_samples`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("wan_samples has %d rows, want 1 (one per minute)", n)
	}
	if !sampledAt.Equal(sampledAt.UTC().Truncate(time.Minute)) {
		t.Errorf("sampled_at %v is not a minute bucket", sampledAt)
	}
	if rx < 80e6 || rx > 120e6 || tx < 8e6 || tx > 12e6 {
		t.Errorf("stored rates rx=%d tx=%d, want ≈100e6/≈10e6", rx, tx)
	}

	// The three fixture leases are in devices; the static one keeps its
	// address, the dynamic ones their active-address.
	devices, err := store.ListNewDevices(ctx, testPool)
	if err != nil {
		t.Fatal(err)
	}
	byMAC := map[string]store.Device{}
	for _, d := range devices {
		byMAC[d.MAC] = d
	}
	if len(devices) != 3 {
		t.Fatalf("got %d devices, want 3: %+v", len(devices), devices)
	}
	if d := byMAC["aa:bb:cc:dd:ee:01"]; d.Hostname != "tvbox" || d.Address != "192.168.88.101" {
		t.Errorf("device :01 = %+v, want hostname tvbox, address from active-address", d)
	}
	if d := byMAC["aa:bb:cc:dd:ee:04"]; d.Address != "192.168.88.10" {
		t.Errorf("static device :04 address = %q", d.Address)
	}
	for _, d := range devices {
		if d.Acknowledged {
			t.Errorf("device %s born acknowledged", d.MAC)
		}
		if time.Since(d.FirstSeen) > time.Minute {
			t.Errorf("device %s first_seen %v is not now", d.MAC, d.FirstSeen)
		}
	}
}

func TestDeviceUpsertNeverClobbersAck(t *testing.T) {
	requireDB(t)
	truncateRouterTables(t)
	ctx := context.Background()
	mac := "aa:bb:cc:dd:ee:01"

	if err := store.UpsertDevice(ctx, testPool, mac, "tvbox", "192.168.88.101", time.Now()); err != nil {
		t.Fatal(err)
	}
	first, err := store.ListNewDevices(ctx, testPool)
	if err != nil || len(first) != 1 {
		t.Fatalf("first list: %d devices, err %v", len(first), err)
	}
	firstSeen := first[0].FirstSeen

	if ok, err := store.AckDevice(ctx, testPool, mac); err != nil || !ok {
		t.Fatalf("ack: ok=%v err=%v", ok, err)
	}
	// A later poll upserts the same MAC with a new hostname and address:
	// acknowledged and first_seen survive, hostname/address refresh.
	later := time.Now().Add(time.Minute)
	if err := store.UpsertDevice(ctx, testPool, mac, "renamed", "192.168.88.200", later); err != nil {
		t.Fatal(err)
	}
	var ack bool
	var hostname, address string
	var fs time.Time
	if err := testPool.QueryRow(ctx,
		`SELECT acknowledged, hostname, address, first_seen FROM devices WHERE mac = $1`, mac).
		Scan(&ack, &hostname, &address, &fs); err != nil {
		t.Fatal(err)
	}
	if !ack {
		t.Error("acknowledged was clobbered by an upsert")
	}
	if !fs.Equal(firstSeen) {
		t.Errorf("first_seen changed: %v → %v", firstSeen, fs)
	}
	if hostname != "renamed" || address != "192.168.88.200" {
		t.Errorf("hostname/address not refreshed: %q %q", hostname, address)
	}
	// An acknowledged device is not NEW anymore.
	newDevs, err := store.ListNewDevices(ctx, testPool)
	if err != nil || len(newDevs) != 0 {
		t.Fatalf("after ack: %d new devices, err %v", len(newDevs), err)
	}
	// An unknown MAC answers 404-material: no row matched.
	if ok, err := store.AckDevice(ctx, testPool, "aa:bb:cc:dd:ee:99"); err != nil || ok {
		t.Errorf("ack unknown: ok=%v err=%v", ok, err)
	}
}

func TestPanelDataUnreachable(t *testing.T) {
	requireDB(t)
	truncateRouterTables(t)
	ctx := context.Background()

	// A closed server: the poll fails, the error is remembered, and
	// PanelData reports it instead of failing (§6: degrade, never fail).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := srv.URL
	srv.Close()

	p := NewPoller(testPool, testCfg(deadURL))
	p.PollOnce(ctx)

	panel, err := PanelData(ctx, testPool, p)
	if err != nil {
		t.Fatalf("PanelData failed on unreachable router: %v", err)
	}
	if !panel.Unreachable {
		t.Error("panel does not report unreachable")
	}
	if panel.ErrText == "" {
		t.Error("no error text for the panels to show")
	}
	if panel.Internet.RXText != "—" || panel.Internet.TXText != "—" {
		t.Errorf("rates should be — without data: %q %q", panel.Internet.RXText, panel.Internet.TXText)
	}
}
