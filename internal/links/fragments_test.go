package links

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The fragment refresh (§7): every live section is also served standalone at
// /fragment/<name>, rendered from the same template partial the index uses.

// fragmentNamesAll lists the live sections in one place for the tests.
var fragmentNamesAll = []string{"checks", "electricity", "internet", "wifi", "devices", "prs"}

// seedPanelData fills the tables the live fragments render from: one price
// slot covering now (so the electricity panel has data) and two wan_samples
// rows (so the WAN area chart draws). Relative times only (§0).
func seedPanelData(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	if _, err := testPool.Exec(ctx,
		`INSERT INTO electricity_prices (starts_at, price_eur_mwh_novat) VALUES ($1, 100.0)`,
		now.Truncate(15*time.Minute)); err != nil {
		t.Fatalf("seed price: %v", err)
	}
	for _, at := range []time.Time{now.Add(-time.Minute), now} {
		if _, err := testPool.Exec(ctx,
			`INSERT INTO wan_samples (sampled_at, rx_bps, tx_bps) VALUES ($1, 50000000, 10000000)`, at); err != nil {
			t.Fatalf("seed wan sample: %v", err)
		}
	}
}

func TestFragmentsServed(t *testing.T) {
	resetTables(t)
	seedPanelData(t)

	for _, name := range fragmentNamesAll {
		rec := get(t, "/fragment/"+name)
		if rec.Code != http.StatusOK {
			t.Errorf("GET /fragment/%s = %d, want %d", name, rec.Code, http.StatusOK)
			continue
		}
		body := rec.Body.String()
		if !strings.HasPrefix(strings.TrimSpace(body), "<") {
			t.Errorf("fragment %s does not look like an HTML fragment: %.120q", name, body)
		}
	}

	// §10 smoke check 2: the electricity fragment contains "c/kWh".
	if rec := get(t, "/fragment/electricity"); !strings.Contains(rec.Body.String(), "c/kWh") {
		t.Errorf("electricity fragment does not contain c/kWh: %.200q", rec.Body.String())
	}
	// With two samples the WAN chart draws its two areas.
	if body := get(t, "/fragment/internet").Body.String(); !strings.Contains(body, `class="area area-rx"`) {
		t.Errorf("internet fragment is missing the WAN area chart: %.300q", body)
	}
}

func TestFragmentUnknownName(t *testing.T) {
	resetTables(t)
	for _, name := range []string{"nope", "health", "tiles"} { // health and tiles: removed
		if rec := get(t, "/fragment/"+name); rec.Code != http.StatusNotFound {
			t.Errorf("GET /fragment/%s = %d, want %d", name, rec.Code, http.StatusNotFound)
		}
	}
}

func TestIndexAdvertisesRefresh(t *testing.T) {
	resetTables(t)
	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, name := range fragmentNamesAll {
		if !strings.Contains(body, `data-fragment="`+name+`"`) {
			t.Errorf("index is missing the %s fragment element", name)
		}
	}
	// Every live element carries its refresh interval too.
	for _, attr := range []string{`data-refresh="10"`, `data-refresh="30"`, `data-refresh="60"`} {
		if !strings.Contains(body, attr) {
			t.Errorf("index is missing %s", attr)
		}
	}
	// The no-JS page still renders everything server-side.
	for _, want := range []string{"Status checks", `aria-label="Electricity cost"`, "</span>Electricity cost</h2>"} {
		if !strings.Contains(body, want) {
			t.Errorf("index is missing %s", want)
		}
	}
}

// The store-level guard the fragment content depends on: without prices the
// electricity fragment degrades but still answers 200.
func TestElectricityFragmentDegrades(t *testing.T) {
	resetTables(t)
	if _, err := testPool.Exec(context.Background(), `DELETE FROM electricity_prices`); err != nil {
		t.Fatalf("clear prices: %v", err)
	}
	rec := get(t, "/fragment/electricity")
	if rec.Code != http.StatusOK {
		t.Errorf("GET /fragment/electricity = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "No data.") {
		t.Errorf("electricity fragment lost its no-data state: %.200q", rec.Body.String())
	}
}

func TestCountChecks(t *testing.T) {
	group := func(statuses ...checks.Status) checks.CheckGroup {
		var g checks.CheckGroup
		for _, s := range statuses {
			g.Checks = append(g.Checks, checks.CheckStatus{Status: s})
		}
		return g
	}
	for _, tc := range []struct {
		name      string
		groups    []checks.CheckGroup
		up, total int
	}{
		{"no checks", nil, 0, 0},
		{"all up", []checks.CheckGroup{group(checks.StatusUp, checks.StatusUp)}, 2, 2},
		{"several down in two groups", []checks.CheckGroup{
			group(checks.StatusUp, checks.StatusDown), group(checks.StatusDown)}, 1, 3},
		{"warning and unknown count as up", []checks.CheckGroup{
			group(checks.StatusWarn, checks.StatusUnknown, checks.StatusDown)}, 2, 3},
	} {
		if up, total := countChecks(tc.groups); up != tc.up || total != tc.total {
			t.Errorf("%s: countChecks = %d/%d, want %d/%d", tc.name, up, total, tc.up, tc.total)
		}
	}
}

// The title of the checks panel shows how many checks are up.
func TestChecksFragmentCount(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	title := func() string {
		t.Helper()
		before, _, _ := strings.Cut(get(t, "/fragment/checks").Body.String(), "</h2>")
		return before
	}
	if got := title(); !strings.Contains(got, "Status checks") || strings.Contains(got, " up</span>") {
		t.Errorf("title without checks = %q, want no count", got)
	}

	for _, name := range []string{"web", "nas"} { // no result yet: unknown
		if _, err := store.CreateCheck(ctx, testPool, store.Check{Name: name, Type: "tcp", Target: "nas.lan:22"}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := title(), `<span class="nc-muted">2/2 up</span>`; !strings.Contains(got, want) {
		t.Errorf("title = %q, want %s", got, want)
	}

	if err := store.InsertCheckResult(ctx, testPool, store.CheckResult{Name: "nas", CheckedAt: time.Now(), OK: false}); err != nil {
		t.Fatal(err)
	}
	if got, want := title(), `<span class="checks-down">1/2 up</span>`; !strings.Contains(got, want) {
		t.Errorf("title = %q, want %s", got, want)
	}
}

// The pull request panel is on the page even when GitHub is not configured.
func TestPullRequestPanelUnconfigured(t *testing.T) {
	resetTables(t)
	for _, path := range []string{"/", "/fragment/prs"} {
		if body := get(t, path).Body.String(); !strings.Contains(body, "set github.accounts") {
			t.Errorf("%s does not say that GitHub is not configured", path)
		}
	}
}
