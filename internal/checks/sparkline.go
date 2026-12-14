// The per-check latency sparkline (PLAN.md §6): a small SVG polyline of the
// check's recent latencies, built on web.SVGDoc's numbers-only contract.
package checks

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/sigurs/home-dashboard/internal/web"
)

const (
	// sparkPoints is how many recent results the sparkline draws — ≈ the
	// last hour at the default 30 s interval, but bounded by recency so a
	// check that only runs hourly still shows its last day (recorded).
	sparkPoints = 24

	// sparkWindow bounds the query: only results this recent count.
	sparkWindow = 24 * time.Hour

	// Sparkline geometry in viewBox units; app.css sizes the SVG.
	sparkW = 64
	sparkH = 18
)

// SparklineSVG draws one polyline through the latencies in ms, oldest
// first. Fewer than two points cannot draw a line, so it returns "" — the
// row keeps its "—" metrics and renders no sparkline element. The scale
// floors at 1 ms so a zero-latency run still draws a visible line.
//
// Every coordinate is a formatted number — no user text ever reaches the
// SVG — so web.SVGDoc's template.HTML result is safe.
func SparklineSVG(latencies []int) template.HTML {
	if len(latencies) < 2 {
		return ""
	}
	hi := 1
	for _, v := range latencies {
		if v > hi {
			hi = v
		}
	}
	// A 1 px margin keeps the line inside the viewBox at any value.
	const m = 1.0
	xOf := func(i int) float64 {
		return m + float64(i)/float64(len(latencies)-1)*(sparkW-2*m)
	}
	yOf := func(v int) float64 { return sparkH - m - float64(v)/float64(hi)*(sparkH-2*m) }

	var b strings.Builder
	b.WriteString(`<polyline class="spark" points="`)
	for i, v := range latencies {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", xOf(i), yOf(v))
	}
	b.WriteString(`"/>`)
	return web.SVGDoc(sparkW, sparkH, b.String())
}
