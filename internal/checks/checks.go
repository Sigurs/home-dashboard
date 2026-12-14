// Package checks runs the configured status checks (HTTP, TCP, SSH), stores
// every result in check_results and classifies them for the status panel
// (PLAN.md §6). Checks come from config.yaml only: an unauthenticated LAN
// app must not let anyone aim requests at arbitrary hosts (§6).
package checks

import (
	"bufio"
	"context"
	"crypto/tls"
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

// run performs one check of the configured type, bounded by timeout.
func run(ctx context.Context, c config.Check, timeout time.Duration) result {
	switch c.Type {
	case "http":
		return checkHTTP(ctx, c, timeout)
	case "tcp":
		return checkTCP(ctx, c, timeout)
	case "ssh":
		return checkSSH(ctx, c, timeout)
	default:
		// Config validation rejects unknown types, so this cannot happen
		// with a loaded config; it keeps `run` total.
		return result{detail: "unknown check type " + c.Type}
	}
}

// checkHTTP does one GET (§6). Healthy means status 200–399 or the
// configured expect_status. Latency is measured around the request; for
// HTTPS the server certificate's expiry comes from resp.TLS, the TLS
// connection state the client already did the handshake for — no second
// connection needed.
func checkHTTP(ctx context.Context, c config.Check, timeout time.Duration) result {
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
func checkTCP(ctx context.Context, c config.Check, timeout time.Duration) result {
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
func checkSSH(ctx context.Context, c config.Check, timeout time.Duration) result {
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

// Start runs every configured check in its own goroutine until ctx — the
// server's shared shutdown context — is cancelled, the same pattern as the
// retention job (PLAN.md §5/§6). Each check fires immediately, then once
// per its interval; goroutines are Go's lightweight threads (Python would
// use asyncio tasks), and ctx is how the outside world tells them to stop.
func Start(ctx context.Context, pool *pgxpool.Pool, checks []config.Check) {
	for _, c := range checks {
		// The loop variable is copied into the goroutine's parameter so
		// every goroutine sees its own check.
		go func(c config.Check) {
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
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				runAndStore(ctx, pool, c, timeout)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}(c)
	}
}

// runAndStore performs one check, inserts its result row and logs one line
// (PLAN.md §6 cross-cutting: name, ok, latency, error).
func runAndStore(ctx context.Context, pool *pgxpool.Pool, c config.Check, timeout time.Duration) {
	r := run(ctx, c, timeout)
	latencyMS := int(r.latency.Milliseconds())

	err := store.InsertCheckResult(ctx, pool, store.CheckResult{
		Name:          c.Name,
		CheckedAt:     time.Now(),
		OK:            r.ok,
		LatencyMS:     latencyMS,
		Detail:        r.detail,
		CertExpiresAt: r.certExpiry,
	})
	if err != nil {
		// A cancelled context (shutdown) is the expected failure here.
		if ctx.Err() == nil {
			slog.Error("check result", "name", c.Name, "err", err)
		}
		return
	}

	if r.ok {
		slog.Info("check", "name", c.Name, "ok", true, "latency_ms", latencyMS)
	} else {
		slog.Warn("check", "name", c.Name, "ok", false, "latency_ms", latencyMS, "err", r.detail)
	}
}
