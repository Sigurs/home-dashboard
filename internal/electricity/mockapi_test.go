package electricity

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
)

// TestFetchOneAgainstMockapiFixture proves the compose stack end to end:
// the mockapi's /TodayAndDayForward answer parses with the phase-5 fetcher
// and lands in electricity_prices (PLAN.md §11 row 6). The fixtures package
// is the same one cmd/mockapi serves — one source of truth.
func TestFetchOneAgainstMockapiFixture(t *testing.T) {
	requireDB(t)
	truncatePrices(t)

	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)

	cfg := testElectricityCfg()
	cfg.Electricity.URL = srv.URL + "/TodayAndDayForward"

	n, err := FetchOne(context.Background(), testPool, cfg.Electricity)
	if err != nil {
		t.Fatalf("FetchOne against the fixture: %v", err)
	}
	if n < 96 {
		t.Errorf("stored %d slots, want at least one day", n)
	}
	// The generated slots cover today + tomorrow in Helsinki from local
	// midnight, so a slot always starts within the last 30 minutes: the
	// panel would show data, not "No data." (§11 row 6).
	if got := countPriceRows(t, time.Now().Add(-30*time.Minute)); got == 0 {
		t.Error("no stored slots at or after 30 minutes ago")
	}
}
