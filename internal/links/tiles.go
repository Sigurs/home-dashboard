// Summary tiles (PLAN.md §7): the at-a-glance row above the panels. Built
// from the panel data the page already renders — no new queries, and
// deliberately no re-query of the router (the poller's snapshot is the only
// source). Each tile degrades on its own: "—" plus a short hint, never an
// error.
package links

import (
	"fmt"

	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/electricity"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
)

// Tile is one summary box: the name of a theme icon, a value line and a sub line. A degraded
// tile carries "—" as its value and the reason as its sub line. Class is an
// optional extra colour class (the price's classification, "down"). Secret
// is the name of a private check, shown blurred in front of the sub line.
type Tile struct {
	Icon   string
	Value  string
	Sub    string
	Class  string
	Secret string
}

// buildTiles composes the §7 tile row in diagram order: electricity, WAN,
// checks, wifi. All inputs are the already-computed panel data (nil when a
// panel degraded), so this is a pure function — unit-tested without a
// database.
func buildTiles(checkGroups []checks.CheckGroup, elec *electricity.Panel, mk *mikrotik.Panel) []Tile {
	// Current electricity price with its class label (§6).
	price := Tile{Icon: "bolt", Value: "—", Sub: "no price data"}
	switch {
	case elec != nil && elec.HasData && elec.Current != nil:
		price = Tile{
			Icon: "bolt", Value: elec.Current.Text + " c/kWh",
			Sub: elec.Current.Label, Class: string(elec.Current.Class),
		}
	case elec != nil && !elec.HasData:
		price.Sub = "no prices yet"
	case elec != nil:
		price.Sub = "no price for the current slot"
	}

	// WAN rates and wifi; the hints follow the panels' own
	// degradation states. Health.HasData marks "a poll has landed" (the
	// resource fetch succeeds in the same all-or-nothing cycle as the
	// client list), while Internet.HasData needs a second poll for a rate.
	wan := Tile{Icon: "globe", Value: "—", Sub: "router data unavailable"}
	wifi := Tile{Icon: "wifi", Value: "—", Sub: "router data unavailable"}
	switch {
	case mk != nil && !mk.Unreachable && mk.Internet.HasData:
		wan = Tile{Icon: "globe", Value: "↓ " + mk.Internet.RXText + "  ↑ " + mk.Internet.TXText, Sub: "Mbit/s"}
		wifi = Tile{Icon: "wifi",
			Value: fmt.Sprintf("%d clients", mk.WiFi.Count),
			Sub:   fmt.Sprintf("%d new devices", len(mk.NewDevices))}
	case mk != nil && !mk.Unreachable && mk.Health.HasData:
		// First poll done: the wifi list is known; the rate needs one more.
		wifi = Tile{Icon: "wifi",
			Value: fmt.Sprintf("%d clients", mk.WiFi.Count),
			Sub:   fmt.Sprintf("%d new devices", len(mk.NewDevices))}
		wan.Sub = "waiting for the first rate"
	case mk != nil && !mk.Unreachable:
		wan.Sub = "waiting for the first poll"
		wifi.Sub = "waiting for the first poll"
	case mk != nil:
		wan.Sub, wifi.Sub = "router unreachable", "router unreachable"
	}

	// Checks up/total. Recorded rule (simple per §7): up = total − down,
	// so an unknown check (a fresh start) counts as up; the sub line names
	// the first down check when any is down ("nas-ssh down" in §7).
	var total, downs int
	var firstDown *checks.CheckStatus
	for _, g := range checkGroups {
		for _, c := range g.Checks {
			total++
			if c.Status == checks.StatusDown {
				downs++
				if firstDown == nil {
					firstDown = &c
				}
			}
		}
	}
	checksTile := Tile{Icon: "pulse", Value: fmt.Sprintf("%d/%d up", total-downs, total)}
	switch {
	case total == 0:
		checksTile.Sub = "no checks configured"
	case downs > 0 && firstDown.Private:
		checksTile.Secret, checksTile.Sub, checksTile.Class = firstDown.Name, "down", "down"
	case downs > 0:
		checksTile.Sub, checksTile.Class = firstDown.Name+" down", "down"
	default:
		checksTile.Sub = "all up"
	}

	return []Tile{price, wan, checksTile, wifi}
}
