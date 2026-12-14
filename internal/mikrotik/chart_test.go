package mikrotik

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/store"
)

// The builder is pure: synthetic samples around a synthetic now (§0), no
// database and no wall clock.

func TestWanChartWellFormed(t *testing.T) {
	now := time.Now()
	samples := []store.WanSample{
		{At: now.Add(-2 * time.Hour), RxBps: 50e6, TxBps: 10e6},
		{At: now.Add(-time.Hour), RxBps: 80e6, TxBps: 20e6},
		{At: now, RxBps: 30e6, TxBps: 5e6},
	}
	svg := string(wanChartSVG(samples, now))
	if err := xml.Unmarshal([]byte(svg), &xml.Name{}); err != nil {
		t.Fatalf("chart is not well-formed XML: %v\n%s", err, svg)
	}
	for _, class := range []string{"area-rx", "area-tx"} {
		if !strings.Contains(svg, `class="area `+class+`"`) {
			t.Errorf("chart is missing the %s area:\n%s", class, svg)
		}
	}
	// Numbers-only contract: NaN/Inf would render as "NaN"/"+Inf" in the
	// path data and break the XML consumers' expectations.
	for _, bad := range []string{"NaN", "Inf"} {
		if strings.Contains(svg, bad) {
			t.Errorf("chart contains %q:\n%s", bad, svg)
		}
	}
}

func TestWanChartTooFewSamples(t *testing.T) {
	now := time.Now()
	// An area needs two points: empty and single-sample inputs produce the
	// empty SVGDoc (no area paths), and PanelData leaves Chart empty so the
	// template shows the empty state.
	for _, samples := range [][]store.WanSample{
		nil,
		{{At: now, RxBps: 1, TxBps: 2}},
	} {
		svg := string(wanChartSVG(samples, now))
		if strings.Contains(svg, "<path") {
			t.Errorf("chart with %d samples drew an area path:\n%s", len(samples), svg)
		}
		if !strings.Contains(svg, "</svg>") {
			t.Errorf("chart with %d samples is not an SVG document:\n%s", len(samples), svg)
		}
	}
}

func TestWanChartQuietDataIsFinite(t *testing.T) {
	// Zero and tiny rates must not produce NaN/Inf or negative coordinates
	// (the 1 Mbit/s floor is what keeps the scale sane).
	now := time.Now()
	samples := []store.WanSample{
		{At: now.Add(-time.Minute), RxBps: 0, TxBps: 0},
		{At: now, RxBps: 123, TxBps: 0},
	}
	svg := string(wanChartSVG(samples, now))
	if err := xml.Unmarshal([]byte(svg), &xml.Name{}); err != nil {
		t.Fatalf("chart is not well-formed XML: %v\n%s", err, svg)
	}
	for _, bad := range []string{"NaN", "Inf"} {
		if strings.Contains(svg, bad) {
			t.Errorf("chart contains %q:\n%s", bad, svg)
		}
	}
}
