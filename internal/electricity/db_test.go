package electricity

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

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The database tests (fetcher upsert, panel data) run against a real
// Postgres — the compose test profile provides one via DATABASE_URL; the
// rest of this package's tests skip without it, mirroring the internal/checks
// and internal/links test patterns.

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
	name := fmt.Sprintf("home_dashboard_electricity_test_%d", os.Getpid())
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

// truncatePrices empties electricity_prices so tests stay independent.
func truncatePrices(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), "TRUNCATE electricity_prices"); err != nil {
		t.Fatalf("truncate electricity_prices: %v", err)
	}
}

// countPriceRows counts the stored slots at or after from.
func countPriceRows(t *testing.T, from time.Time) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(),
		"SELECT count(*) FROM electricity_prices WHERE starts_at >= $1", from).Scan(&n); err != nil {
		t.Fatalf("count prices: %v", err)
	}
	return n
}

// fetchFixture builds a spot-hinta.fi-shaped JSON array at runtime (§0: no
// literal timestamps in committed files): n slots starting at the first
// 15-minute mark at or after base, prices rising from 5 c/kWh no VAT.
func fetchFixture(t *testing.T, base time.Time, n int) ([]byte, time.Time) {
	t.Helper()
	start := base.Truncate(15 * time.Minute)
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		at := start.Add(time.Duration(i) * 15 * time.Minute)
		fmt.Fprintf(&b, `{"Rank":%d,"DateTime":%q,"PriceNoTax":%.5f,"PriceWithTax":0}`,
			n-i, at.Format(time.RFC3339), 0.05+float64(i)*0.01)
	}
	b.WriteByte(']')
	return []byte(b.String()), start
}

// testElectricityCfg is the config the panel tests use: UTC keeps the
// expectations independent of the host's zone; the display maths are covered
// by the pure tests.
func testElectricityCfg() *config.Config {
	return &config.Config{
		Timezone: "UTC",
		Electricity: config.Electricity{
			URL: "http://unused.invalid", VATPercent: 0, MarginCPerKWh: 0,
			CheapBelow: 5, ExpensiveAbove: 15, Windows: []string{"1h", "3h"},
		},
	}
}

func TestFetchOneUpsertIsIdempotent(t *testing.T) {
	requireDB(t)
	truncatePrices(t)
	body, start := fetchFixture(t, time.Now(), 8)
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
	defer srv.Close()

	cfg := testElectricityCfg()
	cfg.Electricity.URL = srv.URL

	// Fetch the same fixture twice: the upsert must leave one row per slot
	// (§6: fetching twice is harmless).
	n1, err := FetchOne(context.Background(), testPool, cfg.Electricity)
	if err != nil {
		t.Fatalf("first FetchOne: %v", err)
	}
	n2, err := FetchOne(context.Background(), testPool, cfg.Electricity)
	if err != nil {
		t.Fatalf("second FetchOne: %v", err)
	}
	if n1 != 8 || n2 != 8 {
		t.Errorf("FetchOne stored %d and %d slots, want 8 and 8", n1, n2)
	}
	if got := countPriceRows(t, start.Add(-time.Minute)); got != 8 {
		t.Errorf("stored %d rows after two fetches, want 8", got)
	}
	if gotUA != "home-dashboard" {
		t.Errorf("User-Agent = %q, want home-dashboard (§6)", gotUA)
	}
}

func TestFetchOneFailuresKeepData(t *testing.T) {
	requireDB(t)
	truncatePrices(t)
	// Seed one slot first, so "keeps data" has something to keep.
	base := time.Now().Truncate(15 * time.Minute)
	if err := store.UpsertPrices(context.Background(), testPool, []store.Price{
		{StartsAt: base, PriceEURMWh: 50},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	tests := map[string]http.HandlerFunc{
		"status 500":   func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"garbage body": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("not json")) },
		"empty array":  func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) },
		"oversized":    func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 2*1024*1024)) },
	}
	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			cfg := testElectricityCfg()
			cfg.Electricity.URL = srv.URL
			if _, err := FetchOne(context.Background(), testPool, cfg.Electricity); err == nil {
				t.Errorf("%s: FetchOne succeeded, want an error", name)
			}
		})
	}
	// The seeded row survived every failed fetch (§6: keep cached data).
	if got := countPriceRows(t, base.Add(-time.Minute)); got != 1 {
		t.Errorf("stored %d rows after failed fetches, want the 1 seeded row", got)
	}
}

func TestPanelDataNoData(t *testing.T) {
	requireDB(t)
	truncatePrices(t)
	p, err := PanelData(context.Background(), testPool, testElectricityCfg())
	if err != nil {
		t.Fatalf("PanelData: %v", err)
	}
	if p.HasData || p.Stale || p.Current != nil {
		t.Errorf("empty database = %+v, want no data", p)
	}
}

func TestPanelDataWithPrices(t *testing.T) {
	requireDB(t)
	truncatePrices(t)
	ctx := context.Background()
	now := time.Now()
	currentSlot := now.Truncate(15 * time.Minute)

	// Slots from 2 h before now to 30 h after: coverage extends well past
	// the 24 h horizon, so the panel is fresh. A 1-hour dip (2.0 c/kWh) at
	// slots +8…+11 and a 3-hour dip (5.0 c/kWh) at slots +40…+51. With 0 %
	// VAT and no margin, displayed c/kWh = stored EUR/MWh / 10.
	var prices []store.Price
	for i := -8; i <= 120; i++ {
		eurMWh := 100.0
		if i >= 8 && i <= 11 {
			eurMWh = 20
		}
		if i >= 40 && i <= 51 {
			eurMWh = 50
		}
		prices = append(prices, store.Price{
			StartsAt:    currentSlot.Add(time.Duration(i) * 15 * time.Minute),
			PriceEURMWh: eurMWh,
		})
	}
	if err := store.UpsertPrices(ctx, testPool, prices); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	p, err := PanelData(ctx, testPool, testElectricityCfg())
	if err != nil {
		t.Fatalf("PanelData: %v", err)
	}
	if !p.HasData {
		t.Fatal("HasData = false, want true")
	}
	if p.Stale {
		t.Error("Stale = true, want fresh (coverage extends 30 h out)")
	}
	if p.Current == nil {
		t.Fatal("Current = nil, want the slot containing now")
	}
	// The current slot (i = 0) costs 10.0 c/kWh.
	if p.Current.Text != "10.00" || p.Current.Label != "normal" {
		t.Errorf("Current = %+v, want 10.00 normal", *p.Current)
	}
	// Today's stats: whatever the hour the test runs at, they are numbers
	// and min ≤ avg ≤ max (the exact values depend on the run time).
	if p.TodayAvg == "—" || p.TodayMin == "—" || p.TodayMax == "—" {
		t.Errorf("today's stats = %s/%s/%s, want numbers", p.TodayAvg, p.TodayMin, p.TodayMax)
	} else {
		avg := parseFloat(t, p.TodayAvg)
		min := parseFloat(t, p.TodayMin)
		max := parseFloat(t, p.TodayMax)
		if !(min <= avg && avg <= max) {
			t.Errorf("today's stats inconsistent: min %g avg %g max %g", min, avg, max)
		}
	}
	// The chart is present and well-formed.
	if !strings.Contains(string(p.Chart), "<rect") {
		t.Error("chart has no bars")
	}
	assertWellFormedSVG(t, p.Chart)

	// The cheapest 1h window is the dip at slots +8…+11.
	if len(p.Windows) != 2 {
		t.Fatalf("got %d windows, want 2", len(p.Windows))
	}
	one := p.Windows[0]
	wantStart := currentSlot.Add(8 * 15 * time.Minute)
	if !one.Found || one.StartText != wantStart.Format("Mon 15:04") || one.Avg.Text != "2.00" {
		t.Errorf("1h window = %+v, want start %s average 2.00", one, wantStart.Format("Mon 15:04"))
	}
	three := p.Windows[1]
	wantStart3 := currentSlot.Add(40 * 15 * time.Minute)
	if !three.Found || three.StartText != wantStart3.Format("Mon 15:04") || three.Avg.Text != "5.00" {
		t.Errorf("3h window = %+v, want start %s average 5.00", three, wantStart3.Format("Mon 15:04"))
	}
}

// "Today" is the calendar day of the configured timezone, not of the process
// (UTC in the container). At any moment at least one of these two zones is on
// another date than the process, so the test does not depend on when it runs.
// The Etc names have inverted signs: Etc/GMT-14 is UTC+14.
func TestPanelDataTodayInConfiguredTimezone(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	for _, zone := range []string{"Etc/GMT-14", "Etc/GMT+12"} {
		t.Run(zone, func(t *testing.T) {
			truncatePrices(t)
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatalf("load %s: %v", zone, err)
			}
			now := time.Now().In(loc)
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

			// Yesterday 10, today 20 and tomorrow 30 c/kWh.
			var prices []store.Price
			for i := -96; i < 192; i++ {
				eurMWh := 200.0
				if i < 0 {
					eurMWh = 100
				} else if i >= 96 {
					eurMWh = 300
				}
				prices = append(prices, store.Price{
					StartsAt:    today.Add(time.Duration(i) * 15 * time.Minute),
					PriceEURMWh: eurMWh,
				})
			}
			if err := store.UpsertPrices(ctx, testPool, prices); err != nil {
				t.Fatalf("upsert: %v", err)
			}

			cfg := testElectricityCfg()
			cfg.Timezone = zone
			p, err := PanelData(ctx, testPool, cfg)
			if err != nil {
				t.Fatalf("PanelData: %v", err)
			}
			if p.TodayMin != "20.00" || p.TodayAvg != "20.00" || p.TodayMax != "20.00" {
				t.Errorf("today's min/avg/max = %s/%s/%s, want 20.00 for all", p.TodayMin, p.TodayAvg, p.TodayMax)
			}
			if p.Current == nil || p.Current.Text != "20.00" {
				t.Errorf("Current = %+v, want 20.00", p.Current)
			}
		})
	}
}

func TestPanelDataStale(t *testing.T) {
	requireDB(t)
	truncatePrices(t)
	ctx := context.Background()
	now := time.Now()
	currentSlot := now.Truncate(15 * time.Minute)

	// Coverage ends at the slot starting now+60 min (it ends at now+75 min,
	// within the 2 h window → stale, per the NOTES.md interpretation).
	var prices []store.Price
	for i := -8; i <= 4; i++ {
		prices = append(prices, store.Price{
			StartsAt:    currentSlot.Add(time.Duration(i) * 15 * time.Minute),
			PriceEURMWh: 100,
		})
	}
	if err := store.UpsertPrices(ctx, testPool, prices); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	p, err := PanelData(ctx, testPool, testElectricityCfg())
	if err != nil {
		t.Fatalf("PanelData: %v", err)
	}
	if !p.HasData {
		t.Fatal("HasData = false, want true")
	}
	if !p.Stale {
		t.Error("Stale = false, want true (latest slot ends within 2 h)")
	}
	// The cached data is still shown.
	if p.Current == nil || p.Current.Text == "" {
		t.Error("stale panel does not show the cached current price")
	}
}

// parseFloat parses one of the panel's preformatted numbers; it fails the
// test on bad input.
func parseFloat(t *testing.T, s string) float64 {
	t.Helper()
	var f float64
	if _, err := fmt.Sscanf(s, "%g", &f); err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return f
}
