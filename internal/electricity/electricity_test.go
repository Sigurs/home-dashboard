package electricity

import (
	"encoding/xml"
	"fmt"
	"html/template"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The tests below are pure (no database): parsing, the display maths, the
// classification, the cheapest windows, the stale rule and the chart. The
// fetcher's upsert and the panel's queries are tested against the real
// database in db_test.go. Times are computed at runtime from dates (§0: no
// literal timestamps in committed files).

func testLocation(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Helsinki")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func assertWellFormedSVG(t *testing.T, svg template.HTML) {
	t.Helper()
	var doc xml.Name
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("chart SVG is not well-formed XML: %v\n%s", err, svg)
	}
	if doc.Local != "svg" {
		t.Errorf("SVG root element = %q, want svg", doc.Local)
	}
}

// --- parsing the fixture (§6) ------------------------------------------------

func TestParseResponseFixture(t *testing.T) {
	// The verified §6 response shape (2026-12-13): a JSON array of
	// {"Rank":…,"DateTime":…,"PriceNoTax":…,"PriceWithTax":…}. §0 forbids
	// literal timestamps in committed files, so the fixture is generated at
	// runtime — with a winter (+02:00) and a summer (+03:00) offset to prove
	// DateTime is parsed as an instant, not as wall-clock in a fixed zone.
	winter := time.Date(2026, 12, 13, 0, 0, 0, 0, time.FixedZone("", 2*60*60))
	summer := time.Date(2026, 6, 15, 0, 0, 0, 0, time.FixedZone("", 3*60*60))
	body := fmt.Sprintf(
		`[{"Rank":4,"DateTime":%q,"PriceNoTax":0.05427,"PriceWithTax":0.06811},`+
			`{"Rank":3,"DateTime":%q,"PriceNoTax":-0.01234,"PriceWithTax":-0.00153},`+
			`{"Rank":5,"DateTime":%q,"PriceNoTax":0.08,"PriceWithTax":0.1004}]`,
		winter.Format(time.RFC3339),
		summer.Format(time.RFC3339),
		summer.Add(15*time.Minute).Format(time.RFC3339))

	prices, err := parseResponse([]byte(body))
	if err != nil {
		t.Fatalf("parseResponse: %v", err)
	}
	if len(prices) != 3 {
		t.Fatalf("got %d prices, want 3", len(prices))
	}
	// The instants survive the offset notation…
	if !prices[0].StartsAt.Equal(winter) {
		t.Errorf("winter instant = %v, want %v", prices[0].StartsAt, winter)
	}
	if !prices[1].StartsAt.Equal(summer) {
		t.Errorf("summer instant = %v, want %v", prices[1].StartsAt, summer)
	}
	if !prices[2].StartsAt.Equal(summer.Add(15 * time.Minute)) {
		t.Errorf("third instant = %v, want summer+15min", prices[2].StartsAt)
	}
	// …and PriceNoTax (EUR/kWh) is stored as EUR/MWh, no VAT.
	for i, want := range []float64{54.27, -12.34, 80.0} {
		if math.Abs(prices[i].PriceEURMWh-want) > 1e-9 {
			t.Errorf("price[%d] = %g EUR/MWh, want %g", i, prices[i].PriceEURMWh, want)
		}
	}
}

func TestParseResponseBadBodies(t *testing.T) {
	for name, body := range map[string]string{
		"empty array":  `[]`,
		"garbage":      `not json`,
		"no usable dt": `[{"Rank":1,"DateTime":"garbage","PriceNoTax":1.0}]`,
	} {
		if _, err := parseResponse([]byte(body)); err == nil {
			t.Errorf("%s: parseResponse succeeded, want an error", name)
		}
	}
	// One unusable entry among usable ones: the usable ones survive.
	good := time.Date(2026, 12, 13, 0, 0, 0, 0, time.FixedZone("", 2*60*60))
	body := fmt.Sprintf(`[{"Rank":1,"DateTime":"oops","PriceNoTax":1.0},`+
		`{"Rank":2,"DateTime":%q,"PriceNoTax":0.05}]`, good.Format(time.RFC3339))
	prices, err := parseResponse([]byte(body))
	if err != nil {
		t.Fatalf("parseResponse: %v", err)
	}
	if len(prices) != 1 || !prices[0].StartsAt.Equal(good) {
		t.Errorf("prices = %+v, want only the usable slot", prices)
	}
}

// --- VAT and margin maths (§6) ------------------------------------------------

func TestDisplayCPerKWh(t *testing.T) {
	// displayed = EUR/MWh / 1000 × (1 + VAT/100) × 100 + margin.
	// The verified fixture price 0.05427 EUR/kWh no VAT at 25.5 % VAT is
	// 6.810885 c/kWh — the API's own PriceWithTax (0.06811 EUR/kWh) to more
	// decimals.
	got := DisplayCPerKWh(54.27, 25.5, 0)
	if math.Abs(got-6.810885) > 1e-6 {
		t.Errorf("DisplayCPerKWh(54.27, 25.5, 0) = %g, want 6.810885", got)
	}
	// Two decimals in the main display, three in tooltips (§6).
	if s := fmt.Sprintf("%.2f", got); s != "6.81" {
		t.Errorf("main display = %q, want 6.81", s)
	}
	if s := fmt.Sprintf("%.3f", got); s != "6.811" {
		t.Errorf("tooltip = %q, want 6.811", s)
	}
	// With a 2 c/kWh supplier margin.
	if got := DisplayCPerKWh(54.27, 25.5, 2.0); math.Abs(got-8.810885) > 1e-6 {
		t.Errorf("with margin = %g, want 8.810885", got)
	}
	// Negative spot prices stay negative after VAT.
	if got := DisplayCPerKWh(-12.34, 25.5, 0); got >= 0 {
		t.Errorf("negative price displayed as %g, want < 0", got)
	}
}

// --- classification (§6) ------------------------------------------------------

func TestClassify(t *testing.T) {
	cheapBelow, expensiveAbove := 5.0, 15.0
	tests := []struct {
		price float64
		want  Class
	}{
		{-5, ClassNegative}, {-0.01, ClassNegative},
		// The cheap boundary is inclusive (§6 task wording "at/below",
		// recorded in NOTES.md).
		{0, ClassCheap}, {4.999, ClassCheap}, {5.0, ClassCheap},
		{5.001, ClassNormal}, {10, ClassNormal}, {14.999, ClassNormal},
		// The expensive boundary is inclusive ("at/above").
		{15.0, ClassExpensive}, {20, ClassExpensive},
	}
	for _, tc := range tests {
		if got := Classify(tc.price, cheapBelow, expensiveAbove); got != tc.want {
			t.Errorf("Classify(%g) = %q, want %q", tc.price, got, tc.want)
		}
	}
}

func TestClassAlwaysHasLabel(t *testing.T) {
	// §6: a text label ALWAYS accompanies the colour, for colour-blind
	// readers. Every class must carry a non-empty label, and priceView must
	// copy it next to the two-decimal text.
	prices := map[Class]float64{
		ClassCheap: 4, ClassNormal: 10, ClassExpensive: 20, ClassNegative: -1,
	}
	for class, price := range prices {
		v := priceView(price, 5, 15)
		if v.Class != class {
			t.Errorf("price %g classified %q, want %q", price, v.Class, class)
		}
		if v.Label == "" || v.Label != string(class) {
			t.Errorf("class %q rendered without its label (label = %q)", class, v.Label)
		}
		if v.Text == "" || v.Precise == "" {
			t.Errorf("class %q has empty display text", class)
		}
	}
}

// --- stale rule (§6) -----------------------------------------------------------

func TestIsStale(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	// Stale when the latest slot ends within 2 h of now (NOTES.md):
	if !IsStale(now.Add(90*time.Minute), now) {
		t.Error("a slot ending in 90 min should be stale")
	}
	if !IsStale(now.Add(2*time.Hour), now) {
		t.Error("a slot ending exactly at the window edge should be stale")
	}
	if !IsStale(now.Add(-time.Hour), now) {
		t.Error("coverage that already ended should be stale")
	}
	if IsStale(now.Add(2*time.Hour+time.Minute), now) {
		t.Error("a slot ending beyond the window should be fresh")
	}
	if IsStale(now.Add(26*time.Hour), now) {
		t.Error("coverage into tomorrow (a healthy fetcher) should be fresh")
	}
}

// --- cheapest windows (§6) -----------------------------------------------------

// windowCfg is the test config: with 0 % VAT and no margin, the displayed
// c/kWh equals the stored EUR/MWh divided by 10, which keeps the fixture
// maths obvious.
func windowCfg() config.Electricity {
	return config.Electricity{
		VATPercent: 0, MarginCPerKWh: 0, CheapBelow: 5, ExpensiveAbove: 15,
		Windows: []string{"1h", "3h"},
	}
}

func TestCheapestWindows(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 6, 15, 8, 0, 0, 0, loc)
	// 26 h of slots at 10.0 c/kWh (stored 100 EUR/MWh), with a 1-hour dip to
	// 2.0 (slots 20–23) and a separate 3-hour dip to 5.0 (slots 60–71).
	var prices []store.Price
	for i := 0; i < 104; i++ {
		eurMWh := 100.0
		if i >= 20 && i <= 23 {
			eurMWh = 20
		}
		if i >= 60 && i <= 71 {
			eurMWh = 50
		}
		prices = append(prices, store.Price{
			StartsAt:    now.Add(time.Duration(i) * 15 * time.Minute),
			PriceEURMWh: eurMWh,
		})
	}

	wins := cheapestWindows(prices, now, windowCfg(), loc)
	if len(wins) != 2 {
		t.Fatalf("got %d windows, want 2", len(wins))
	}

	one := wins[0]
	wantStart := now.Add(20 * 15 * time.Minute) // the 1-hour dip
	if !one.Found || one.Duration != "1h" {
		t.Fatalf("1h window = %+v, want found", one)
	}
	if one.StartText != wantStart.Format("Mon 15:04") {
		t.Errorf("1h start = %q, want %q", one.StartText, wantStart.Format("Mon 15:04"))
	}
	if one.EndText != wantStart.Add(time.Hour).Format("Mon 15:04") {
		t.Errorf("1h end = %q, want %q", one.EndText, wantStart.Add(time.Hour).Format("Mon 15:04"))
	}
	if one.Avg.Text != "2.00" {
		t.Errorf("1h average = %q, want 2.00", one.Avg.Text)
	}

	three := wins[1]
	wantStart3 := now.Add(60 * 15 * time.Minute) // the 3-hour dip
	if !three.Found || three.Duration != "3h" {
		t.Fatalf("3h window = %+v, want found", three)
	}
	if three.StartText != wantStart3.Format("Mon 15:04") {
		t.Errorf("3h start = %q, want %q", three.StartText, wantStart3.Format("Mon 15:04"))
	}
	if three.EndText != wantStart3.Add(3*time.Hour).Format("Mon 15:04") {
		t.Errorf("3h end = %q, want %q", three.EndText, wantStart3.Add(3*time.Hour).Format("Mon 15:04"))
	}
	if three.Avg.Text != "5.00" {
		t.Errorf("3h average = %q, want 5.00", three.Avg.Text)
	}
}

func TestCheapestWindowsShortData(t *testing.T) {
	// Fewer slots than a duration's length remain in the next 24 h: that
	// duration renders "—" (Found false) and nothing fails (the graceful
	// choice recorded in NOTES.md). Only 6 slots (1.5 h) are stored.
	now := time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC)
	var prices []store.Price
	for i := 0; i < 6; i++ {
		prices = append(prices, store.Price{
			StartsAt:    now.Add(time.Duration(i) * 15 * time.Minute),
			PriceEURMWh: 100,
		})
	}
	wins := cheapestWindows(prices, now, windowCfg(), time.UTC)
	if !wins[0].Found {
		t.Error("the 1h window fits in 6 slots and should be found")
	}
	if wins[0].Avg.Text != "10.00" {
		t.Errorf("1h average = %q, want 10.00", wins[0].Avg.Text)
	}
	if wins[1].Found {
		t.Error("the 3h window cannot fit in 6 slots and should render —")
	}
}

func TestCheapestWindowsGap(t *testing.T) {
	// A hole in the data: runs must never span it. Two 1-hour blocks
	// (slots 0–3 and 10–13) with the second one cheaper; the window must
	// start in the cheap block, proving the gap was not bridged.
	now := time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC)
	var prices []store.Price
	for _, i := range []int{0, 1, 2, 3, 10, 11, 12, 13} {
		eurMWh := 100.0
		if i >= 10 {
			eurMWh = 20
		}
		prices = append(prices, store.Price{
			StartsAt:    now.Add(time.Duration(i) * 15 * time.Minute),
			PriceEURMWh: eurMWh,
		})
	}
	wins := cheapestWindows(prices, now, windowCfg(), time.UTC)
	one := wins[0]
	wantStart := now.Add(10 * 15 * time.Minute)
	if !one.Found || one.StartText != wantStart.Format("Mon 15:04") || one.Avg.Text != "2.00" {
		t.Errorf("1h window = %+v, want the cheap block starting at %s with average 2.00",
			one, wantStart.Format("Mon 15:04"))
	}
}

// --- daylight-saving days (§6) -------------------------------------------------

// daySlots generates the 15-minute slot starts of one local day: start at
// local midnight and advance 15 minutes (absolute time) until the next local
// midnight, so the slot count falls out of the calendar — 96 normally, 92 on
// Finland's spring-forward day, 100 on the fall-back day. Generated from
// code, never literal fixtures with times in them (§0, §6).
func daySlots(t *testing.T, loc *time.Location, year int, month time.Month, day int) []time.Time {
	t.Helper()
	start := time.Date(year, month, day, 0, 0, 0, 0, loc)
	next := start.AddDate(0, 0, 1)
	var out []time.Time
	for at := start; at.Before(next); at = at.Add(slotDuration) {
		out = append(out, at)
	}
	return out
}

func TestDaySlotCounts(t *testing.T) {
	loc := testLocation(t)
	// Finland's DST boundaries are the last Sunday of March (spring forward,
	// 23 h) and the last Sunday of October (fall back, 25 h). Only the dates
	// are fixed here (§0); the slot timestamps are generated above.
	tests := []struct {
		name  string
		year  int
		month time.Month
		day   int
		want  int
	}{
		{"normal summer day", 2026, time.June, 15, 96},
		{"spring-forward", 2026, time.March, 29, 92},
		{"fall-back", 2026, time.October, 25, 100},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if n := len(daySlots(t, loc, tc.year, tc.month, tc.day)); n != tc.want {
				t.Errorf("%s day has %d slots, want %d", tc.name, n, tc.want)
			}
		})
	}
}

func TestChartHandlesDSTDays(t *testing.T) {
	loc := testLocation(t)
	cfg := config.Electricity{
		VATPercent: 25.5, MarginCPerKWh: 0, CheapBelow: 5, ExpensiveAbove: 15,
		Windows: []string{"1h", "3h"},
	}
	days := []struct {
		name string
		y    int
		m    time.Month
		d    int
		want int
	}{
		{"spring-forward", 2026, time.March, 29, 92},
		{"fall-back", 2026, time.October, 25, 100},
	}
	for _, day := range days {
		t.Run(day.name, func(t *testing.T) {
			slots := daySlots(t, loc, day.y, day.m, day.d)
			if len(slots) != day.want {
				t.Fatalf("generated %d slots, want %d", len(slots), day.want)
			}
			// One price per slot, varying, including negatives.
			prices := make([]store.Price, len(slots))
			for i, at := range slots {
				prices[i] = store.Price{
					StartsAt:    at,
					PriceEURMWh: float64(i%7)*20 - 10, // −10 … 110 EUR/MWh
				}
			}
			midnight := slots[0].AddDate(0, 0, 1)

			// The chart handles both days without panicking or
			// mis-aligning: well-formed, one bar + one hover rect per
			// slot, everything inside the viewBox.
			svg := chartSVG(prices, slots[0], midnight, midnight, slots[0].Add(6*time.Hour), cfg, loc)
			assertWellFormedSVG(t, svg)
			// now sits exactly on slot 24's start, so that slot also
			// draws its highlight band: one rect more than 2 per slot.
			if n := strings.Count(string(svg), "<rect"); n != 2*len(slots)+1 {
				t.Errorf("chart has %d rects, want %d (one bar + one hover rect per slot, plus the now-band)", n, 2*len(slots)+1)
			}
			if n := strings.Count(string(svg), "now-band"); n != 1 {
				t.Errorf("chart has %d now-bands, want exactly one", n)
			}
			if n := strings.Count(string(svg), "data-tip="); n != len(slots) {
				t.Errorf("chart has %d hover tooltips, want one per slot", n)
			}
			if !strings.Contains(string(svg), `data-tip="00:00 · `) {
				t.Error("the first slot's tooltip does not start with its 00:00 time")
			}
			if !strings.Contains(string(svg), "now-line") || !strings.Contains(string(svg), "midnight-line") {
				t.Error("chart is missing the now marker or the midnight line")
			}
			var doc struct {
				Rects []struct {
					X      float64 `xml:"x,attr"`
					Y      float64 `xml:"y,attr"`
					Width  float64 `xml:"width,attr"`
					Height float64 `xml:"height,attr"`
				} `xml:"rect"`
			}
			if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
				t.Fatalf("unmarshal chart: %v", err)
			}
			for i, r := range doc.Rects {
				if r.X < 0 || r.X+r.Width > chartW+0.01 || r.Y < -0.01 || r.Y+r.Height > chartH+0.01 {
					t.Errorf("bar %d at (%.2f, %.2f %.2fx%.2f) escapes the viewBox", i, r.X, r.Y, r.Width, r.Height)
				}
			}

			// The window logic handles both days too: with a full day of
			// data both windows are found and start inside the day.
			wins := cheapestWindows(prices, slots[0], cfg, loc)
			for _, w := range wins {
				if !w.Found {
					t.Errorf("%s day: %s window not found although a full day of slots exists", day.name, w.Duration)
				}
			}
		})
	}
}

func TestChartEmptyAndOutsideRange(t *testing.T) {
	loc := testLocation(t)
	cfg := config.Electricity{VATPercent: 25.5, CheapBelow: 5, ExpensiveAbove: 15}
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, loc)
	next := day.AddDate(0, 0, 1)

	// No slots → a well-formed, empty SVG (the no-data case).
	empty := chartSVG(nil, day, next, next, day.Add(time.Hour), cfg, loc)
	assertWellFormedSVG(t, empty)
	if strings.Contains(string(empty), "<rect") {
		t.Errorf("empty chart contains bars: %s", empty)
	}

	// now outside the chart span → no now marker, still well-formed.
	outside := chartSVG(
		[]store.Price{{StartsAt: day, PriceEURMWh: 50}},
		day, next, next, next.Add(time.Hour), cfg, loc)
	assertWellFormedSVG(t, outside)
	if strings.Contains(string(outside), "now-line") {
		t.Error("chart draws a now marker outside the chart span")
	}
}
