package github

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
)

// cycleTimeout bounds one poll with all its requests.
const cycleTimeout = 60 * time.Second

// manualGap is how long after a poll a manual refresh asks GitHub nothing: the
// page has no login, and GitHub's hourly limit is shared by all tokens of the
// owner.
const manualGap = 10 * time.Second

// Poller asks GitHub on a timer and on a manual refresh, and keeps the last
// result in memory; the panel only reads that. Each mutex guards the fields
// below it.
type Poller struct {
	cfg config.GitHub
	cli *Client

	running sync.Mutex // held during a poll, so that only one runs
	lastEnd time.Time

	mu          sync.Mutex // never held during a poll: pages load meanwhile
	last        searchResult
	lastOK      time.Time // zero: no success yet
	errText     string    // "" = the last cycle succeeded
	pausedUntil time.Time // rate limit: send nothing before this time
}

// NewPoller builds a poller without starting it (the tests run single cycles).
func NewPoller(cfg config.GitHub) *Poller {
	return &Poller{cfg: cfg, cli: NewClient(cfg)}
}

// Start polls immediately and then once per poll_interval until ctx, the
// server's shutdown context, is cancelled. Without a token or accounts it
// sends nothing.
func Start(ctx context.Context, cfg config.GitHub) *Poller {
	p := NewPoller(cfg)
	if cfg.Configured() {
		go p.run(ctx)
	}
	return p
}

func (p *Poller) run(ctx context.Context) {
	interval, err := time.ParseDuration(p.cfg.PollInterval)
	if err != nil {
		// Config validation already rejects bad durations.
		slog.Error("github poll", "err", err)
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		p.cycle(ctx, 0)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Refresh polls now, unless the last poll has only just ended, and returns when
// the result is stored. Without a token or accounts it sends nothing.
func (p *Poller) Refresh(ctx context.Context) {
	if !p.cfg.Configured() {
		return
	}
	// WithoutCancel: the poll goes on when the browser that asked for it leaves.
	p.cycle(context.WithoutCancel(ctx), manualGap)
}

// cycle runs one poll, or none if the last one ended less than gap ago. A
// caller that waited for a running poll therefore returns with its result.
func (p *Poller) cycle(ctx context.Context, gap time.Duration) {
	p.running.Lock()
	defer p.running.Unlock()
	if time.Since(p.lastEnd) < gap {
		return
	}
	p.PollOnce(ctx)
	p.lastEnd = time.Now()
}

// PollOnce runs one cycle and logs exactly one line about it, unless GitHub
// asked us to wait: then it does nothing. The line holds no titles and no
// repository names.
func (p *Poller) PollOnce(ctx context.Context) {
	start := time.Now()
	p.mu.Lock()
	paused := start.Before(p.pausedUntil)
	p.mu.Unlock()
	if paused {
		return
	}

	cycleCtx, cancel := context.WithTimeout(ctx, cycleTimeout)
	defer cancel()
	res, err := p.cli.search(cycleCtx)
	listed := err == nil
	checkErrors := 0
	if err == nil {
		checkErrors, err = p.readChecks(cycleCtx, res.pulls)
	}
	if ctx.Err() != nil {
		return // shutting down
	}

	p.mu.Lock()
	if listed {
		p.last, p.lastOK = res, time.Now()
	}
	p.errText = ""
	if err != nil {
		p.errText = err.text
		if err.pause > 0 {
			p.pausedUntil = time.Now().Add(err.pause)
		}
	}
	p.mu.Unlock()

	ready, unknown := 0, 0
	for i := range res.pulls {
		switch s, _ := res.pulls[i].status(); s {
		case statusReady:
			ready++
		case statusUnknown:
			unknown++
		}
	}
	attrs := []any{
		"ok", err == nil, "accounts", len(p.cfg.Accounts),
		"pull_requests", len(res.pulls), "ready", ready, "unknown", unknown,
		"unreadable", res.unreadable, "incomplete", res.incomplete, "check_errors", checkErrors,
		"rate_remaining", res.rateRemaining, "graphql_errors", res.errorTypes,
		"duration_ms", time.Since(start).Milliseconds(),
	}
	if err != nil {
		slog.Warn("github poll", append(attrs, "err", err.text, "detail", err.detail, "pause_s", int(err.pause.Seconds()))...)
		return
	}
	slog.Info("github poll", attrs...)
}

// readChecks fills in the check state of every pull request whose status
// depends on it, one request after the other, as GitHub asks for. A failure
// leaves only that row unknown; a rate limit ends the cycle's requests and is
// returned.
func (p *Poller) readChecks(ctx context.Context, pulls []pull) (failed int, limit *pollError) {
	for i := range pulls {
		if _, _, ok := pulls[i].earlyStatus(); ok {
			continue
		}
		if ctx.Err() != nil {
			failed++
			continue
		}
		state, err := p.cli.checks(ctx, &pulls[i])
		pulls[i].checks = state
		if err != nil {
			failed++
			if err.pause > 0 {
				return failed, err
			}
		}
	}
	return failed, nil
}
