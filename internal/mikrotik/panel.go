// Panel data for the three router panels (PLAN.md §6/§7): the Internet
// rates, the joined wifi clients and the new devices.
// The display strings are precomputed so the template stays dumb — the
// checks/electricity PanelData pattern.
package mikrotik

import (
	"context"
	"fmt"
	"html/template"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/store"
)

// Panel is the rendered data of the three router sections. Unreachable is
// set while the last poll failed: the template then shows "router
// unreachable" with ErrText instead of the panel content (§6 — the rest of
// the page keeps working). A zero Snapshot (the poller never ran) renders
// the "waiting" state: no error, just no data yet.
type Panel struct {
	Unreachable bool
	ErrText     string
	Polled      bool // a poll has succeeded, so the client list is known

	Internet   Internet
	WiFi       WiFi
	NewDevices []NewDevice
}

// Internet is the WAN rate and public-IP panel. Chart holds the 24 h area
// SVG when the window has at least two wan_samples rows, and is empty
// otherwise — the template then shows the empty-state message.
type Internet struct {
	HasData  bool // two successful polls happened (a rate exists)
	RXText   string
	TXText   string
	PublicIP string
	Chart    template.HTML
}

// WiFi is the wifi clients table. HasBand tells the template whether the
// configured wifi_source provides a band field at all (only "wifi" does).
type WiFi struct {
	HasBand bool
	Count   int
	Clients []WifiClient
}

// WifiClient is one joined registration entry.
type WifiClient struct {
	Name   string
	MAC    string
	Signal string
	Rate   string
	Uptime string
	Band   string
}

// NewDevice is one entry of the new-devices list. FirstSeenText is relative
// to now, computed at runtime (no literal times, §0).
type NewDevice struct {
	Hostname      string
	MAC           string
	Address       string
	FirstSeenText string
}

// PanelData builds the three router panels: the live state comes from the
// poller's in-memory snapshot, the new devices from the devices table
// (§6: unacknowledged, first seen within 7 days). An unreachable router is
// NOT an error here — it renders Unreachable with the remembered error;
// only a database failure returns an error, which the index handler
// degrades like the other panels. cfg rides along on the poller (p.cfg),
// so the signature mirrors the other panels' (ctx, pool, …).
func PanelData(ctx context.Context, pool *pgxpool.Pool, p *Poller) (*Panel, error) {
	s := p.Snapshot()
	panel := &Panel{Polled: !s.lastPoll.IsZero()}

	if s.lastErr != "" {
		panel.Unreachable = true
		panel.ErrText = s.lastErr
	}

	if s.hasRate {
		panel.Internet.HasData = true
		panel.Internet.RXText = formatRate(s.rx)
		panel.Internet.TXText = formatRate(s.tx)
	} else {
		panel.Internet.RXText, panel.Internet.TXText = "—", "—"
	}
	if s.publicIP != "" {
		panel.Internet.PublicIP = s.publicIP
	} else {
		panel.Internet.PublicIP = "—"
	}

	panel.WiFi.Clients = s.clients
	panel.WiFi.Count = len(s.clients)
	panel.WiFi.HasBand = s.source == "wifi"

	devices, err := store.ListNewDevices(ctx, pool)
	if err != nil {
		return nil, err
	}
	now := time.Now()

	// The 24 h area chart (§6): one query over the window. Fewer than two
	// rows leave Chart empty and the template shows the empty state.
	samples, err := store.WanSamplesSince(ctx, pool, now.Add(-wanWindow))
	if err != nil {
		return nil, err
	}
	if len(samples) >= 2 {
		panel.Internet.Chart = wanChartSVG(samples, now)
	}

	for _, d := range devices {
		panel.NewDevices = append(panel.NewDevices, NewDevice{
			Hostname:      d.Hostname,
			MAC:           d.MAC,
			Address:       orDash(d.Address),
			FirstSeenText: relTime(now.Sub(d.FirstSeen)),
		})
	}
	return panel, nil
}

// joinWiFiClients matches registration entries to DHCP leases by MAC and
// builds the wifi panel rows (§6): the display name is the lease comment,
// else the host-name, else the MAC address; rows are sorted by name. MACs
// are compared normalized (trimmed, lowercase) on both sides.
func joinWiFiClients(regs []RegEntry, leases []Lease) []WifiClient {
	byMAC := make(map[string]Lease, len(leases))
	for _, l := range leases {
		if mac := NormalizeMAC(l.MAC); mac != "" {
			byMAC[mac] = l
		}
	}
	out := make([]WifiClient, 0, len(regs))
	for _, r := range regs {
		mac := NormalizeMAC(r.MAC)
		name := mac
		if l, ok := byMAC[mac]; ok {
			switch {
			case l.Comment != "":
				name = l.Comment
			case l.Hostname != "":
				name = l.Hostname
			}
		}
		out = append(out, WifiClient{
			Name: name, MAC: mac,
			Signal: orDash(r.Signal), Rate: orDash(r.Rate),
			Uptime: orDash(r.Uptime), Band: orDash(r.Band),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// formatRate renders a bit/s rate as Mbit/s with one decimal (§6).
func formatRate(bps float64) string { return fmt.Sprintf("%.1f", bps/1e6) }

// relTime renders how long ago an event happened ("just now", "12 min ago",
// "3 h ago", "9 d ago") — computed at runtime, so no committed file carries
// a timestamp (§0).
func relTime(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	default:
		return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
