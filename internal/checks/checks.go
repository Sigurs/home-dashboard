// Package checks runs the status checks (HTTP, TCP, SSH), stores every
// result in check_results and classifies them for the status panel (PLAN.md
// §6). The check definitions live in the database (openspec change
// db-backed-checks): the YAML config only seeds them at startup, and a
// reconciler keeps the running set in sync with the stored list — checks are
// added, edited and deleted through the web UI without a restart.
package checks

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// SlowThreshold is the latency above which an otherwise-healthy check turns
// yellow (§6). It is a constant, not a config key: the plan fixes the
// default at 1000 ms and config.example.yaml must stay the exact §9 example.
const SlowThreshold = 1000 * time.Millisecond

// certWarningWindow: a certificate expiring within this window makes the
// check yellow (§6).
const certWarningWindow = 14 * 24 * time.Hour

// result is one check run.
type result struct {
	ok         bool
	latency    time.Duration
	detail     string // status text, or the error when down (shown on hover)
	certExpiry *time.Time
}

// run performs one check of the stored type, bounded by timeout.
func run(ctx context.Context, c store.Check, timeout time.Duration) result {
	switch c.Type {
	case "http":
		return checkHTTP(ctx, c, timeout)
	case "tcp":
		return checkTCP(ctx, c, timeout)
	case "ssh":
		return checkSSH(ctx, c, timeout)
	default:
		// The store's validation and the table's CHECK constraint reject
		// unknown types, so this cannot happen with a stored row; it keeps
		// `run` total.
		return result{detail: "unknown check type " + c.Type}
	}
}

// checkHTTP does one GET (§6). Healthy means status 200–399 or the
// configured expect_status. Latency is measured around the request; for
// HTTPS the server certificate's expiry comes from resp.TLS, the TLS
// connection state the client already did the handshake for — no second
// connection needed.
func checkHTTP(ctx context.Context, c store.Check, timeout time.Duration) result {
	// context.WithTimeout cancels the request after the check's timeout;
	// the request context is what net/http observes, so no extra deadline
	// plumbing is needed here (unlike the raw net.Conn checkers below).
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := &http.Client{
		// Never follow redirects (§6: not even to the same host — the
		// simplest compliant option). CheckRedirect returning
		// http.ErrUseLastResponse makes Do return the 3xx as-is, and 3xx
		// is already inside the healthy 200–399 range.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	// Close the client's idle connections when the run ends; otherwise a
	// keep-alive socket would linger until the transport's idle timeout.
	defer client.CloseIdleConnections()
	if c.TLSSkipVerify {
		// Per-check opt-in (§6), e.g. for self-signed home services.
		client.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // §6 tls_skip_verify
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Target, nil)
	if err != nil {
		return result{detail: err.Error()}
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return result{latency: latency, detail: err.Error()}
	}
	defer resp.Body.Close()

	ok := (resp.StatusCode >= 200 && resp.StatusCode <= 399) ||
		resp.StatusCode == c.ExpectStatus
	r := result{ok: ok, latency: latency, detail: resp.Status}
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		exp := resp.TLS.PeerCertificates[0].NotAfter
		r.certExpiry = &exp
	}
	return r
}

// checkTCP opens a TCP connection and closes it (§6). The dialer's Timeout
// bounds the connection attempt; DialContext also stops when ctx is
// cancelled.
func checkTCP(ctx context.Context, c store.Check, timeout time.Duration) result {
	dialer := &net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", c.Target)
	latency := time.Since(start)
	if err != nil {
		return result{latency: latency, detail: err.Error()}
	}
	conn.Close()
	return result{ok: true, latency: latency, detail: "ok"}
}

// checkSSH dials TCP and reads one line (§6): healthy means the line starts
// with "SSH-". It never authenticates and never reads further.
func checkSSH(ctx context.Context, c store.Check, timeout time.Duration) result {
	dialer := &net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", c.Target)
	latency := time.Since(start)
	if err != nil {
		return result{latency: latency, detail: err.Error()}
	}
	defer conn.Close()
	// A raw net.Conn does not observe context cancellation, so the check's
	// timeout becomes an explicit read deadline on the connection.
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return result{latency: latency, detail: err.Error()}
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return result{latency: latency, detail: err.Error()}
	}
	if !strings.HasPrefix(line, "SSH-") {
		return result{latency: latency, detail: "no SSH banner: " + strings.TrimSpace(line)}
	}
	return result{ok: true, latency: latency, detail: "ok"}
}

// safetyReconcileInterval is the slow safety ticker of the reconciler
// (design Decision 3): even if a reload signal is lost (channel full,
// handler crash between write and signal), an external database edit
// converges within one tick. A variable so tests can shorten it.
var safetyReconcileInterval = 60 * time.Second

// checkRun is one running check: its cancellable child context plus the
// definition snapshot used to detect edits (only the fields the goroutine
// uses — group and private are panel-only and never force a restart).
type checkRun struct {
	cancel context.CancelFunc
	check  store.Check
}

// sameDef reports whether a stored change affects the running goroutine.
func sameDef(a, b store.Check) bool {
	return a.Target == b.Target && a.Type == b.Type &&
		a.Interval == b.Interval && a.Timeout == b.Timeout &&
		a.ExpectStatus == b.ExpectStatus && a.TLSSkipVerify == b.TLSSkipVerify &&
		a.SNMPEnabled == b.SNMPEnabled && a.SNMPHost == b.SNMPHost
}

// Start runs the check reconciler until ctx — the server's shared shutdown
// context — is cancelled. A single long-lived goroutine keeps the running
// set (map keyed by check name) in sync with the stored check list: it
// starts checks that appeared, cancels checks that were removed or edited
// (the edit restarts the goroutine with the new definition) and leaves the
// rest running. Reconcile happens at startup, on every non-blocking send
// on reload (the CRUD handlers signal after a successful write) and on the
// slow safety ticker; the channel coalesces bursts, and reconcile is cheap
// (one SELECT plus a map diff). Each check fires immediately, then once per
// its interval — the same run/store/log behavior as before, now per check
// with its own child context so a removed or edited check's in-flight run
// stops at its next context observation. creds are the SNMP credentials for
// the checks that have SNMP switched on.
func Start(ctx context.Context, pool *pgxpool.Pool, reload chan struct{}, creds config.SNMP) {
	go reconcileLoop(ctx, pool, reload, creds)
}

func reconcileLoop(ctx context.Context, pool *pgxpool.Pool, reload chan struct{}, creds config.SNMP) {
	running := map[string]*checkRun{}
	safety := time.NewTicker(safetyReconcileInterval)
	defer safety.Stop()
	reconcile(ctx, pool, creds, running)
	for {
		select {
		case <-ctx.Done():
			// The child contexts derive from ctx, so cancelling the
			// parent stops every check goroutine; nothing to clean up.
			return
		case <-reload:
			reconcile(ctx, pool, creds, running)
		case <-safety.C:
			reconcile(ctx, pool, creds, running)
		}
	}
}

// reconcile syncs the running map against the stored check list: start
// missing names, cancel removed or edited ones, restart the edited ones.
func reconcile(ctx context.Context, pool *pgxpool.Pool, creds config.SNMP, running map[string]*checkRun) {
	stored, err := store.ListChecks(ctx, pool)
	if err != nil {
		// A cancelled context is the expected failure (shutdown); anything
		// else is logged and retried on the next trigger — the safety
		// ticker guarantees convergence.
		if ctx.Err() == nil {
			slog.Error("check reconcile", "err", err)
		}
		return
	}
	byName := make(map[string]store.Check, len(stored))
	for _, c := range stored {
		byName[c.Name] = c
	}
	for name, cr := range running {
		c, ok := byName[name]
		if !ok || !sameDef(cr.check, c) {
			cr.cancel()
			delete(running, name)
		}
	}
	for _, c := range stored {
		if _, ok := running[c.Name]; ok {
			continue
		}
		child, cancel := context.WithCancel(ctx)
		running[c.Name] = &checkRun{cancel: cancel, check: c}
		go runLoop(child, pool, creds, c)
	}
}

// runLoop is one check's goroutine: fire immediately, then once per the
// check's interval, until its child context is cancelled. A stored row can
// hold an interval or timeout that validation rejects today; such a check is
// logged and not run (time.NewTicker panics on an interval of zero or less).
func runLoop(ctx context.Context, pool *pgxpool.Pool, creds config.SNMP, c store.Check) {
	interval, err := time.ParseDuration(c.Interval)
	if err != nil {
		slog.Error("check", "name", c.Name, "err", err)
		return
	}
	timeout, err := time.ParseDuration(c.Timeout)
	if err != nil {
		slog.Error("check", "name", c.Name, "err", err)
		return
	}
	if interval <= 0 {
		slog.Error("check", "name", c.Name, "err", fmt.Sprintf("interval %q: must be greater than 0", c.Interval))
		return
	}
	if timeout <= 0 {
		slog.Error("check", "name", c.Name, "err", fmt.Sprintf("timeout %q: must be greater than 0", c.Timeout))
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		runAndStore(ctx, pool, creds, c, timeout)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runAndStore performs one check, inserts its result row and logs one line
// (PLAN.md §6 cross-cutting: name, ok, latency, error). With SNMP switched
// on it also reads the host's metrics, after the check and whatever its
// outcome; they share the row and the log line but never change ok/latency.
func runAndStore(ctx context.Context, pool *pgxpool.Pool, creds config.SNMP, c store.Check, timeout time.Duration) {
	r := run(ctx, c, timeout)
	latencyMS := int(r.latency.Milliseconds())
	var m metrics
	if c.SNMPEnabled {
		m = readMetrics(ctx, creds, c.SNMPHost, timeout)
	}

	err := store.InsertCheckResult(ctx, pool, store.CheckResult{
		Name:          c.Name,
		CheckedAt:     time.Now(),
		OK:            r.ok,
		LatencyMS:     latencyMS,
		Detail:        r.detail,
		CertExpiresAt: r.certExpiry,
		CPUPct:        m.cpu,
		MemPct:        m.mem,
		DiskPct:       m.disk,
		DiskName:      m.diskName,
		DiskDetail:    m.diskDetail,
		MetricsError:  m.err,
	})
	if err != nil {
		// A cancelled context (shutdown) is the expected failure here.
		if ctx.Err() == nil {
			slog.Error("check result", "name", c.Name, "err", err)
		}
		return
	}

	attrs := []any{"name", c.Name, "ok", r.ok, "latency_ms", latencyMS}
	if !r.ok {
		attrs = append(attrs, "err", r.detail)
	}
	if c.SNMPEnabled {
		attrs = append(attrs, m.logAttrs(c.SNMPHost)...)
	}
	if r.ok {
		slog.Info("check", attrs...)
	} else {
		slog.Warn("check", attrs...)
	}
}
