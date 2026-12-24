// Electricity panel data (§6): the current price, today's stats, the
// today+tomorrow chart and the cheapest windows. The display strings are
// precomputed so the template stays dumb — the same pattern as
// checks.PanelData.
package electricity

import (
	"context"
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/web"
)

// Panel is the rendered electricity panel's data. HasData false means no
// prices are stored at all; the template then shows "no data" and ignores
// the rest. Current is nil when no slot covers now (a data gap).
type Panel struct {
	HasData bool
	Stale   bool
	Current *PriceView

	TodayAvg string // "4.21", or "—" without today's slots
	TodayMin string
	TodayMax string

	Chart   template.HTML // the today+tomorrow SVG bar chart
	Windows []WindowView  // one per configured duration
}

// WindowView is one cheapest-window row. Found false (the duration has no
// full contiguous run in the next 24 h) renders "—".
type WindowView struct {
	Duration  string // the configured string, e.g. "1h"
	Found     bool
	StartText string // "Mon 15:04" in the display timezone
	EndText   string
	Avg       PriceView
}

// PanelData builds the electricity panel from electricity_prices: one query
// over [today 00:00, today+2d 00:00) in the display timezone covers the
// chart (today+tomorrow), today's stats and the next-24 h cheapest windows.
// cfg supplies the VAT/margin, the classification thresholds, the window
// durations and the timezone.
func PanelData(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) (*Panel, error) {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("electricity: timezone %q: %w", cfg.Timezone, err)
	}
	now := time.Now().In(loc) // the date below must be the display timezone's
	// today/chartEnd are local midnights; AddDate steps whole calendar days,
	// so it lands on local midnight even across a daylight-saving boundary.
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	chartEnd := today.AddDate(0, 0, 2)

	prices, err := store.PricesBetween(ctx, pool, today, chartEnd)
	if err != nil {
		return nil, err
	}
	p := &Panel{}
	if len(prices) == 0 {
		return p, nil // no data at all → the template shows "no data"
	}
	p.HasData = true
	p.Stale = IsStale(prices[len(prices)-1].StartsAt.Add(slotDuration), now)

	// The current price is the slot that contains now (§6). A gap leaves it
	// nil — the template shows "—" and the stale indicator explains it.
	for _, pr := range prices {
		if !pr.StartsAt.After(now) && now.Before(pr.StartsAt.Add(slotDuration)) {
			v := priceView(DisplayCPerKWh(pr.PriceEURMWh, cfg.Electricity.VATPercent, cfg.Electricity.MarginCPerKWh),
				cfg.Electricity.CheapBelow, cfg.Electricity.ExpensiveAbove)
			p.Current = &v
			break
		}
	}

	// Today's average/min/max over the slots of the display-timezone today.
	tomorrow := today.AddDate(0, 0, 1)
	var sum, minC, maxC float64
	n := 0
	for _, pr := range prices {
		at := pr.StartsAt.In(loc)
		if at.Before(today) || !at.Before(tomorrow) {
			continue
		}
		c := DisplayCPerKWh(pr.PriceEURMWh, cfg.Electricity.VATPercent, cfg.Electricity.MarginCPerKWh)
		if n == 0 || c < minC {
			minC = c
		}
		if n == 0 || c > maxC {
			maxC = c
		}
		sum += c
		n++
	}
	if n > 0 {
		p.TodayAvg = fmt.Sprintf("%.2f", sum/float64(n))
		p.TodayMin = fmt.Sprintf("%.2f", minC)
		p.TodayMax = fmt.Sprintf("%.2f", maxC)
	} else {
		p.TodayAvg, p.TodayMin, p.TodayMax = "—", "—", "—"
	}

	p.Windows = cheapestWindows(prices, now, cfg.Electricity, loc)
	p.Chart = chartSVG(prices, today, chartEnd, tomorrow, now, cfg.Electricity, loc)
	return p, nil
}

// cheapestWindows finds, for each configured duration, the contiguous run of
// 15-minute slots within the next 24 h with the lowest average displayed
// price (§6): 1h = 4 slots, 3h = 12 slots. A duration with no full
// contiguous run in the horizon renders "—" (recorded in NOTES.md). now is
// a parameter so tests use synthetic times (§0).
func cheapestWindows(prices []store.Price, now time.Time, cfg config.Electricity, loc *time.Location) []WindowView {
	horizonEnd := now.Add(24 * time.Hour)
	// The slots inside the horizon, in time order.
	var inHorizon []store.Price
	for _, pr := range prices {
		if !pr.StartsAt.Before(now) && pr.StartsAt.Before(horizonEnd) {
			inHorizon = append(inHorizon, pr)
		}
	}

	out := make([]WindowView, 0, len(cfg.Windows))
	for _, w := range cfg.Windows {
		view := WindowView{Duration: w}
		d, err := time.ParseDuration(w)
		n := int(d / slotDuration)
		if err != nil || n < 1 {
			// Bad or sub-slot duration: config validation already rejects
			// these; this keeps PanelData total. → "—"
			out = append(out, view)
			continue
		}
		best, bestAvg := -1, 0.0
		for i := 0; i+n <= len(inHorizon); i++ {
			// The run must be contiguous: every step exactly one slot.
			contiguous := true
			for j := i + 1; j < i+n; j++ {
				if inHorizon[j].StartsAt.Sub(inHorizon[j-1].StartsAt) != slotDuration {
					contiguous = false
					break
				}
			}
			if !contiguous {
				continue
			}
			sum := 0.0
			for j := i; j < i+n; j++ {
				sum += DisplayCPerKWh(inHorizon[j].PriceEURMWh, cfg.VATPercent, cfg.MarginCPerKWh)
			}
			avg := sum / float64(n)
			if best < 0 || avg < bestAvg {
				best, bestAvg = i, avg // strict <: ties keep the earliest run
			}
		}
		if best >= 0 {
			start := inHorizon[best].StartsAt
			view.Found = true
			view.StartText = start.In(loc).Format("Mon 15:04")
			view.EndText = start.Add(d).In(loc).Format("Mon 15:04")
			view.Avg = priceView(bestAvg, cfg.CheapBelow, cfg.ExpensiveAbove)
		}
		out = append(out, view)
	}
	return out
}

// Chart geometry in viewBox units; app.css scales the SVG to its container.
const (
	chartW = 720
	chartH = 140
)

// chartSVG builds the today+tomorrow bar chart (§6): one bar per 15-minute
// slot coloured by its classification, a marker for now and a line at
// midnight, plus a highlight band over the slot containing now (owner:
// the current time should stand out at a glance). Every slot also gets a
// transparent full-height hover rect
// whose data-tip attribute feeds app.js's cursor tooltip with the
// slot's time and price (owner request); loc formats those times in
// the display timezone.
//
// Bars are laid out by slot index at equal widths. Slots are exactly 15
// minutes apart in absolute time, so index layout and time layout agree —
// including on daylight-saving days, where the fall-back hour repeats a
// wall-clock time but not an instant (the 92- and 100-slot days, §6 tests).
// The now marker and the midnight line are placed by absolute time over the
// chart's span. Negative prices grow below a zero baseline.
//
// Every coordinate is a formatted float — no user text ever reaches the SVG
// — so web.SVGDoc's template.HTML result is safe.
func chartSVG(prices []store.Price, chartStart, chartEnd, midnight, now time.Time, cfg config.Electricity, loc *time.Location) template.HTML {
	if len(prices) == 0 {
		return web.SVGDoc(chartW, chartH, "")
	}

	// The displayed-price range, always including 0 so negative bars have a
	// baseline, with 10 % head- and foot-room.
	displayed := make([]float64, len(prices))
	lo, hi := 0.0, 0.0
	for i, pr := range prices {
		c := DisplayCPerKWh(pr.PriceEURMWh, cfg.VATPercent, cfg.MarginCPerKWh)
		displayed[i] = c
		lo, hi = math.Min(lo, c), math.Max(hi, c)
	}
	if hi == lo {
		hi = lo + 1 // a flat day still draws visible bars
	}
	pad := (hi - lo) * 0.1
	lo, hi = lo-pad, hi+pad
	yOf := func(c float64) float64 { return chartH - (c-lo)/(hi-lo)*chartH }
	zeroY := yOf(0)

	barW := float64(chartW) / float64(len(prices))
	var b strings.Builder
	for i, c := range displayed {
		class := Classify(c, cfg.CheapBelow, cfg.ExpensiveAbove)
		// The slot containing "now" gets a full-height highlight band
		// behind its bar (owner: the current time should stand out);
		// .now-band in app.css colours it.
		if at := prices[i].StartsAt; !now.Before(at) && now.Before(at.Add(slotDuration)) {
			fmt.Fprintf(&b, `<rect class="now-band" x="%.2f" y="0" width="%.2f" height="%d"/>`,
				float64(i)*barW, barW, chartH)
		}
		// A positive bar grows up from the zero line, a negative one down.
		yTop, h := zeroY, 0.0
		if c >= 0 {
			yTop, h = yOf(c), zeroY-yOf(c)
		} else {
			yTop, h = zeroY, yOf(c)-zeroY
		}
		fmt.Fprintf(&b, `<rect class="bar %s" x="%.2f" y="%.2f" width="%.2f" height="%.2f"/>`,
			class, float64(i)*barW, yTop, barW, h)
		// Hover (owner: the usual instant cost-and-when tooltip): a
		// transparent full-height hit rect per slot carries the text in
		// a data-tip attribute; app.js floats one tooltip div at the
		// cursor. The slot time, the
		// formatted price (three decimals, §6) and the class label are
		// generated values, never user text, so the attribute stays safe
		// inside SVGDoc's template.HTML. Tomorrow's slots carry the
		// weekday: the chart spans two days.
		at := prices[i].StartsAt.In(loc)
		when := at.Format("15:04")
		if !at.Before(midnight) {
			when = at.Format("Mon 15:04")
		}
		fmt.Fprintf(&b, `<rect class="bar-hit" x="%.2f" y="0" width="%.2f" height="%d" data-tip="%s · %.3f c/kWh · %s"/>`,
			float64(i)*barW, barW, chartH, when, c, class.Label())
	}

	// The midnight line and the now marker, placed by absolute time.
	span := chartEnd.Sub(chartStart).Seconds()
	midnightX := midnight.Sub(chartStart).Seconds() / span * chartW
	fmt.Fprintf(&b, `<line class="midnight-line" x1="%.2f" y1="0" x2="%.2f" y2="%d"/>`,
		midnightX, midnightX, chartH)
	if !now.Before(chartStart) && now.Before(chartEnd) {
		nowX := now.Sub(chartStart).Seconds() / span * chartW
		fmt.Fprintf(&b, `<line class="now-line" x1="%.2f" y1="0" x2="%.2f" y2="%d"/>`,
			nowX, nowX, chartH)
	}
	return web.SVGDoc(chartW, chartH, b.String())
}
