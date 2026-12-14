// The 24 h WAN area chart (PLAN.md §6/§7): rx and tx as two filled areas on
// one time-scaled chart, built on web.SVGDoc's numbers-only contract — the
// phase-5 electricity bar chart is the precedent.
package mikrotik

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/web"
)

// Chart geometry in viewBox units; app.css scales the SVG to its container
// (the electricity chart's dimensions).
const (
	wanChartW = 720
	wanChartH = 140

	// wanWindow is the chart's time span (§6: "a 24 h SVG area chart").
	wanWindow = 24 * time.Hour

	// wanChartFloorBps keeps a quiet line from being amplified to full
	// height by noise: the scale never goes below 1 Mbit/s (recorded).
	wanChartFloorBps = 1e6
)

// wanChartSVG builds the area chart from wan_samples rows (oldest first).
// Fewer than two samples cannot draw an area, so it returns the empty SVGDoc
// (the phase-5 precedent) and the template shows the empty-state message.
// now is a parameter so tests use synthetic times (§0).
//
// X is TIME-based over [now−24 h, now]: the samples are minute buckets with
// gaps whenever the router was down, so — unlike the electricity chart's
// slot indices — only the time layout is honest. Each series is one closed
// path: along the points, down to the baseline, back to the first x, closed
// (the SVG area-path construction). Both series share the zero baseline;
// CSS classes (not fill attributes) carry the colours because SVG fill
// cannot use var() (§8: rx cyan, tx magenta).
//
// Every coordinate is a formatted float — no user text ever reaches the
// SVG — so web.SVGDoc's template.HTML result is safe.
func wanChartSVG(samples []store.WanSample, now time.Time) template.HTML {
	if len(samples) < 2 {
		return web.SVGDoc(wanChartW, wanChartH, "")
	}

	// Scale to the window max with the floor and 10 % head-room; rates are
	// never negative, so the baseline is 0.
	hi := 0.0
	for _, s := range samples {
		hi = math.Max(hi, math.Max(float64(s.RxBps), float64(s.TxBps)))
	}
	hi = math.Max(hi, wanChartFloorBps) * 1.1

	start := now.Add(-wanWindow)
	xOf := func(at time.Time) float64 {
		return at.Sub(start).Seconds() / wanWindow.Seconds() * wanChartW
	}
	yOf := func(bps float64) float64 { return wanChartH - bps/hi*wanChartH }

	// areaPath draws one closed polygon: the series' points left to right,
	// then down to the baseline and back — the filled area under the line.
	areaPath := func(class string, values []int64) string {
		var b strings.Builder
		fmt.Fprintf(&b, `<path class="area %s" d="M %.2f,%.2f`,
			class, xOf(samples[0].At), yOf(float64(values[0])))
		for i, v := range values {
			fmt.Fprintf(&b, " L %.2f,%.2f", xOf(samples[i].At), yOf(float64(v)))
		}
		fmt.Fprintf(&b, ` L %.2f,%d L %.2f,%d Z"/>`,
			xOf(samples[len(samples)-1].At), wanChartH, xOf(samples[0].At), wanChartH)
		return b.String()
	}

	rx := make([]int64, len(samples))
	tx := make([]int64, len(samples))
	for i, s := range samples {
		rx[i], tx[i] = s.RxBps, s.TxBps
	}

	var b strings.Builder
	// tx first: the smaller magenta area stays visible under the rx fill.
	b.WriteString(areaPath("area-tx", tx))
	b.WriteString(areaPath("area-rx", rx))
	return web.SVGDoc(wanChartW, wanChartH, b.String())
}
