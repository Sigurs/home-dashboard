// Package electricity fetches Finnish spot prices from the configured
// spot-hinta.fi-compatible API, caches them in electricity_prices and builds
// the data for the index page's electricity panel (PLAN.md §6).
package electricity

import (
	"fmt"
	"time"

	// time/tzdata embeds the IANA timezone database in the binary, so
	// time.LoadLocation("Europe/Helsinki") works in the distroless runtime
	// image, which has no system zoneinfo (PLAN.md §3). It also makes the
	// zone available to the tests.
	_ "time/tzdata"
)

// slotDuration is the length of one price slot (§6: 15-minute slots).
const slotDuration = 15 * time.Minute

// staleWindow: the panel is marked stale when the latest stored slot ends
// within this window of now — coverage is about to run out or has run out
// (§6; the interpretation is recorded in NOTES.md).
const staleWindow = 2 * time.Hour

// Class is the §6 price classification of a displayed price. The string
// values double as the CSS class names (colours in app.css) and as the text
// label shown next to the colour for colour-blind readers.
type Class string

const (
	ClassCheap     Class = "cheap"     // green
	ClassNormal    Class = "normal"    // yellow
	ClassExpensive Class = "expensive" // red
	ClassNegative  Class = "negative"  // cyan
)

// Label is the text label of the class. §6: a text label ALWAYS accompanies
// the colour; the class name is the label ("cheap", "normal", "expensive",
// "negative" — recorded in NOTES.md).
func (c Class) Label() string { return string(c) }

// Classify classifies a price AS DISPLAYED (c/kWh incl. VAT and margin)
// against the configured thresholds (§6). Negative prices are checked first
// (a negative price is always cyan, even below cheap_below). The cheap and
// expensive boundaries are inclusive — "at/below cheap_below" is cheap,
// "at/above expensive_above" is expensive (recorded in NOTES.md).
func Classify(displayedCPerKWh, cheapBelow, expensiveAbove float64) Class {
	switch {
	case displayedCPerKWh < 0:
		return ClassNegative
	case displayedCPerKWh <= cheapBelow:
		return ClassCheap
	case displayedCPerKWh >= expensiveAbove:
		return ClassExpensive
	default:
		return ClassNormal
	}
}

// DisplayCPerKWh converts a stored no-VAT EUR/MWh price to the displayed
// c/kWh including VAT and the supplier margin (§6):
//
//	displayed = EUR/MWh / 1000 × (1 + vat_percent/100) × 100 + margin
//
// The API's own PriceWithTax is never stored or used; the dashboard computes
// it so a config change re-prices the whole history.
func DisplayCPerKWh(priceEURMWh, vatPercent, marginCPerKWh float64) float64 {
	return priceEURMWh/1000*(1+vatPercent/100)*100 + marginCPerKWh
}

// PriceView is one displayed price, precomputed for the template so it stays
// dumb (the checks.PanelData pattern): two decimals in the main display,
// three in the tooltip (§6), plus the classification and its text label.
type PriceView struct {
	Text    string // "4.21" — main display, two decimals
	Precise string // "4.213" — tooltip, three decimals
	Class   Class
	Label   string
}

// priceView builds a PriceView from a displayed c/kWh price.
func priceView(displayedC, cheapBelow, expensiveAbove float64) PriceView {
	class := Classify(displayedC, cheapBelow, expensiveAbove)
	return PriceView{
		Text:    fmt.Sprintf("%.2f", displayedC),
		Precise: fmt.Sprintf("%.3f", displayedC),
		Class:   class,
		Label:   class.Label(),
	}
}

// IsStale reports whether the panel should carry the "stale" indicator (§6):
// the latest stored slot's end is within staleWindow of now, i.e. price
// coverage is about to run out or has already run out. A successful fetch
// extends coverage into tomorrow, so a healthy fetcher is never stale (the
// interpretation is recorded in NOTES.md). latestEndsAt is a parameter so
// tests use synthetic times (no literal timestamps in committed files, §0).
func IsStale(latestSlotEndsAt, now time.Time) bool {
	return !latestSlotEndsAt.After(now.Add(staleWindow))
}
