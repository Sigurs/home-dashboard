// SVG chart scaffolding (PLAN.md §4 puts "SVG charts" in internal/web).
//
// This is the one shared piece the dashboard's charts need: the phase-7 WAN
// area chart and latency sparkline build on the same wrapper. The chart
// bodies themselves live with the panel that owns the data.
package web

import (
	"fmt"
	"html/template"
)

// SVGDoc wraps caller-built chart geometry in a responsive <svg> element.
// The viewBox makes the chart scale with its container; app.css sizes it.
//
// The body MUST be markup built only from numbers the caller computed (never
// user-supplied text): the result is a template.HTML value, which
// html/template trusts and therefore does NOT escape.
//
// preserveAspectRatio="none" so a chart box capped by .chart's
// max-height (wide-but-short viewports) fills the width instead of
// letterboxing; uncapped charts size by their intrinsic viewBox ratio,
// so the sparkline (width 4rem, height auto) is unaffected.
func SVGDoc(width, height int, body string) template.HTML {
	return template.HTML(fmt.Sprintf(
		`<svg class="chart" viewBox="0 0 %d %d" preserveAspectRatio="none" aria-hidden="true">%s</svg>`,
		width, height, body))
}
