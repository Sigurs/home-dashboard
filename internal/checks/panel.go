// Status panel data: dot classification (§6) and the grouped template data
// the index page renders.
package checks

import (
	"context"
	"fmt"
	"html/template"
	"strings"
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
// are precomputed so the template stays dumb (html/template only); the
// definition fields (type, target, …) feed the edit-mode form, whose values
// are pre-filled from the stored row.
type CheckStatus struct {
	Name          string
	Status        Status
	LatencyText   string        // "12 ms", or "—" when the check has no result yet
	UptimeText    string        // "97.3%", or "—" without results in the last 24 h
	Detail        string        // status or error text, shown as the dot's tooltip
	Sparkline     template.HTML // the latency sparkline; empty without ≥2 recent results
	Private       bool          // check private: blur the name until clicked
	ID            int64
	Type          string
	Target        string
	Group         string
	Interval      string
	Timeout       string
	ExpectStatus  int
	TLSSkipVerify bool
	SNMPEnabled   bool
	SNMPHost      string
	Metrics       []Metric // the second line; nil when SNMP is off, not read yet or failed
	MetricsText   string   // shown in its place when the latest read failed
	MetricsDetail string   // the line's tooltip: every disk, or why the read failed
}

// Metric is one labelled percentage. Percent is nil when the host did not
// report it.
type Metric struct {
	Label   string
	Percent *int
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

// PanelData builds the status panel's data: every check in the database
// with its latest result, dot classification, 24 h uptime and
// recent-latency sparkline, grouped by the optional group field (ungrouped
// checks first, groups in stored order). Checks without any result yet — a
// fresh start, or a run that has not landed — render an unknown dot and no
// sparkline.
func PanelData(ctx context.Context, pool *pgxpool.Pool) ([]CheckGroup, error) {
	checks, err := store.ListChecks(ctx, pool)
	if err != nil {
		return nil, err
	}
	latest, err := store.LatestCheckResults(ctx, pool)
	if err != nil {
		return nil, err
	}
	uptime, err := store.Uptime24h(ctx, pool)
	if err != nil {
		return nil, err
	}
	// The sparkline's data: the newest sparkPoints results per check within
	// sparkWindow, oldest first (one query, sliced in the store).
	latencies, err := store.RecentCheckLatencies(ctx, pool, time.Now().Add(-sparkWindow), sparkPoints)
	if err != nil {
		return nil, err
	}
	return panelFrom(checks, latest, uptime, latencies), nil
}

// UnknownPanel is the degradation path for PanelData: the configured checks
// rendered with unknown dots and "—" metrics. The index uses it when the
// panel's queries fail — the config list is the best available guess at
// "what should be on the panel" — so a broken database degrades the panel
// instead of failing the page (§6).
func UnknownPanel(checks []config.Check) []CheckGroup {
	stored := make([]store.Check, 0, len(checks))
	for _, c := range checks {
		stored = append(stored, store.Check{
			Name: c.Name, Type: c.Type, Target: c.Target, Group: c.Group,
			Interval: c.Interval, Timeout: c.Timeout, ExpectStatus: c.ExpectStatus,
			TLSSkipVerify: c.TLSSkipVerify, Private: c.Private,
			SNMPEnabled: c.SNMPEnabled, SNMPHost: c.SNMPHost,
		})
	}
	return panelFrom(stored, nil, nil, nil)
}

// setMetrics fills in the check's metrics line: the values, or a message when
// the read failed. It stays empty when the result holds no SNMP read at all
// (SNMP was switched on after that run).
func (st *CheckStatus) setMetrics(r store.CheckResult) {
	switch {
	case r.MetricsError == errNoCredentials:
		// A setup mistake rather than a host problem: say it openly.
		st.MetricsText, st.MetricsDetail = "Metrics unavailable: "+r.MetricsError, r.MetricsError
	case r.MetricsError != "":
		st.MetricsText, st.MetricsDetail = "Metrics unavailable", r.MetricsError
	case r.CPUPct != nil || r.MemPct != nil || r.DiskPct != nil:
		disk := strings.TrimSpace("Disk " + r.DiskName)
		st.Metrics = []Metric{{"CPU", r.CPUPct}, {"RAM", r.MemPct}, {disk, r.DiskPct}}
		st.MetricsDetail = r.DiskDetail
	}
}

// panelFrom groups the checks and fills in their status from the latest
// results, 24 h uptime and recent-latency maps (all may be nil/empty →
// unknown dots, no sparkline). The checks arrive in position order.
func panelFrom(checks []store.Check, latest map[string]store.CheckResult, uptime map[string]float64, latencies map[string][]int) []CheckGroup {
	now := time.Now()

	var ungrouped []CheckStatus
	var groupOrder []string
	byGroup := make(map[string][]CheckStatus)

	for _, c := range checks {
		st := CheckStatus{
			Name: c.Name, Status: StatusUnknown, LatencyText: "—", UptimeText: "—", Private: c.Private,
			ID: c.ID, Type: c.Type, Target: c.Target, Group: c.Group,
			Interval: c.Interval, Timeout: c.Timeout, ExpectStatus: c.ExpectStatus,
			TLSSkipVerify: c.TLSSkipVerify,
			SNMPEnabled:   c.SNMPEnabled, SNMPHost: c.SNMPHost,
		}
		if r, ok := latest[c.Name]; ok {
			st.Status = classify(r.OK,
				time.Duration(r.LatencyMS)*time.Millisecond, r.CertExpiresAt, now, SlowThreshold)
			st.LatencyText = fmt.Sprintf("%d ms", r.LatencyMS)
			st.Detail = r.Detail
			if c.SNMPEnabled {
				st.setMetrics(r)
			}
		}
		if pct, ok := uptime[c.Name]; ok {
			st.UptimeText = fmt.Sprintf("%.1f%%", pct)
		}
		if lats, ok := latencies[c.Name]; ok {
			st.Sparkline = SparklineSVG(lats)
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
