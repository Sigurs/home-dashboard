// Status panel data: dot classification (§6) and the grouped template data
// the index page renders.
package checks

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// Status is the dot classification of one check (§6).
type Status string

const (
	StatusUp      Status = "up"
	StatusDown    Status = "down"
	StatusWarn    Status = "warn"
	StatusUnknown Status = "unknown"
)

// CheckStatus is one rendered row of the status panel. The display strings
// are precomputed so the template stays dumb (html/template only).
type CheckStatus struct {
	Name        string
	Status      Status
	LatencyText string // "12 ms", or "—" when the check has no result yet
	UptimeText  string // "97.3%", or "—" without results in the last 24 h
	Detail      string // status or error text, shown as the dot's tooltip
}

// CheckGroup is the checks sharing one group field; Name "" is the
// heading-less group of ungrouped checks.
type CheckGroup struct {
	Name   string
	Checks []CheckStatus
}

// classify is the §6 dot rule as a pure function: red when down; yellow
// when the certificate expires within certWarningWindow or the latency is
// over the slow threshold; green otherwise. now is a parameter so tests can
// use synthetic dates (no literal timestamps in committed fixtures, §0).
func classify(ok bool, latency time.Duration, certExpiry *time.Time, now time.Time, slow time.Duration) Status {
	if !ok {
		return StatusDown
	}
	if certExpiry != nil && certExpiry.Sub(now) < certWarningWindow {
		return StatusWarn
	}
	if latency > slow {
		return StatusWarn
	}
	return StatusUp
}

// PanelData builds the status panel's data: every configured check with its
// latest result, dot classification and 24 h uptime, grouped by the optional
// group field (ungrouped checks first, groups in config order). Checks
// without any result yet — a fresh start, or a run that has not landed —
// render an unknown dot. The latency sparkline is phase 7; the row layout
// leaves it a free slot (see the template comment in index.html).
func PanelData(ctx context.Context, pool *pgxpool.Pool, checks []config.Check) ([]CheckGroup, error) {
	latest, err := store.LatestCheckResults(ctx, pool)
	if err != nil {
		return nil, err
	}
	uptime, err := store.Uptime24h(ctx, pool)
	if err != nil {
		return nil, err
	}
	return panelFrom(checks, latest, uptime), nil
}

// UnknownPanel is the degradation path for PanelData: the configured checks
// rendered with unknown dots and "—" metrics. The index uses it when the
// panel's queries fail, so a broken database degrades the panel instead of
// failing the page (§6).
func UnknownPanel(checks []config.Check) []CheckGroup {
	return panelFrom(checks, nil, nil)
}

// panelFrom groups the configured checks and fills in their status from the
// latest results and 24 h uptime maps (both may be nil/empty → unknown dots).
func panelFrom(checks []config.Check, latest map[string]store.CheckResult, uptime map[string]float64) []CheckGroup {
	now := time.Now()

	var ungrouped []CheckStatus
	var groupOrder []string
	byGroup := make(map[string][]CheckStatus)

	for _, c := range checks {
		st := CheckStatus{Name: c.Name, Status: StatusUnknown, LatencyText: "—", UptimeText: "—"}
		if r, ok := latest[c.Name]; ok {
			st.Status = classify(r.OK,
				time.Duration(r.LatencyMS)*time.Millisecond, r.CertExpiresAt, now, SlowThreshold)
			st.LatencyText = fmt.Sprintf("%d ms", r.LatencyMS)
			st.Detail = r.Detail
		}
		if pct, ok := uptime[c.Name]; ok {
			st.UptimeText = fmt.Sprintf("%.1f%%", pct)
		}
		if c.Group == "" {
			ungrouped = append(ungrouped, st)
			continue
		}
		if _, seen := byGroup[c.Group]; !seen {
			groupOrder = append(groupOrder, c.Group)
		}
		byGroup[c.Group] = append(byGroup[c.Group], st)
	}

	out := make([]CheckGroup, 0, len(groupOrder)+1)
	if len(ungrouped) > 0 {
		out = append(out, CheckGroup{Checks: ungrouped})
	}
	for _, g := range groupOrder {
		out = append(out, CheckGroup{Name: g, Checks: byGroup[g]})
	}
	return out
}
