// The poller: a goroutine on the shared context that turns router answers
// into traffic rates, wan_samples rows and device bookkeeping (PLAN.md §6),
// the same Start pattern as checks.Start and electricity.Start.
package mikrotik

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

var macPattern = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// NormalizeMAC trims and lowercases a MAC address — the one form every
// devices lookup and upsert uses, so joins and the ack route are
// case-insensitive.
func NormalizeMAC(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidMAC reports whether s is a MAC address in the six-pairs-of-hex-digits
// colon form; the ack route validates its path parameter with it.
func ValidMAC(s string) bool { return macPattern.MatchString(NormalizeMAC(s)) }

// Poller holds the poller state: the in-memory snapshot the panels read
// (last rates, router info, joined wifi clients, last error) plus the
// counter baseline and the wan_samples minute accumulator. The mutex
// guards every field; the snapshot copy is what PanelData renders.
type Poller struct {
	pool *pgxpool.Pool
	cfg  *config.Config
	cli  *Client // nil when NewClient failed (e.g. an unreadable ca_file)

	mu       sync.Mutex
	lastPoll time.Time
	lastErr  string
	rx       float64 // latest good rate, bit/s (kept across a counter reset)
	tx       float64
	hasRate  bool
	res      Resource
	temp     string // "" = the health menu provides no temperature
	clients  []WifiClient
	publicIP string
	source   string

	havePrev       bool      // a counter baseline exists
	prevRx, prevTx int64     //
	prevTime       time.Time // the baseline's read time
	bucket         time.Time // current wan_samples minute bucket
	sumRx, sumTx   int64     // rates summed inside the bucket
	samples        int       // rates counted inside the bucket
}

// NewPoller builds a poller without starting it (the tests use it to run
// single cycles). A client-construction failure is remembered as the last
// error, so the panels report it like any other unreachable router.
func NewPoller(pool *pgxpool.Pool, cfg *config.Config) *Poller {
	p := &Poller{pool: pool, cfg: cfg}
	cli, err := NewClient(cfg.Mikrotik)
	if err != nil {
		p.lastErr = err.Error()
	} else {
		p.cli = cli
	}
	return p
}

// Start runs the poller in a goroutine on the shared context: poll
// immediately, then once per poll_interval (§6: default 10 s from the
// config), until ctx — the server's shutdown context — is cancelled. It
// returns the poller so the index handler can render its state.
func Start(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) *Poller {
	p := NewPoller(pool, cfg)
	go p.run(ctx)
	return p
}

func (p *Poller) run(ctx context.Context) {
	interval, err := time.ParseDuration(p.cfg.Mikrotik.PollInterval)
	if err != nil {
		// Config validation already rejects bad durations; this keeps run
		// total.
		slog.Error("mikrotik poll", "err", err)
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		p.PollOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// PollOnce runs one poll cycle: fetch every endpoint, update the snapshot,
// write the minute-average wan_samples row and upsert the lease MACs into
// devices, and log exactly one line (PLAN.md §6: ok/error per cycle).
func (p *Poller) PollOnce(ctx context.Context) {
	if p.cli == nil {
		p.logFail(ctx, errors.New(p.lastErr))
		return
	}
	mk := p.cfg.Mikrotik

	// Fetch everything; ANY failure makes the cycle a failed poll — the
	// panels then show "router unreachable" with the error (§6).
	res, err := p.cli.Resource(ctx)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	health, err := p.cli.Health(ctx)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	counters, err := p.cli.WANCounters(ctx, mk.WANInterface)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	publicIP, err := p.cli.PublicIP(ctx, mk.WANInterface)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	regs, err := p.cli.RegistrationTable(ctx, mk.WiFiSource)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	leases, err := p.cli.Leases(ctx)
	if err != nil {
		p.logFail(ctx, err)
		return
	}
	now := time.Now()

	// The rate delta uses the elapsed time since the previous cycle's
	// counters; a counter that went down skips the sample (§6). The first
	// cycle only establishes the baseline — no rate yet.
	var rx, tx float64
	var ok bool
	if p.havePrev {
		rx, tx, ok = rateFrom(p.prevRx, p.prevTx, counters, now.Sub(p.prevTime))
	}

	var sample *wanSample
	p.mu.Lock()
	p.lastErr = ""
	p.lastPoll = now
	p.res = res
	p.temp = parseTemperature(health)
	p.publicIP = publicIP
	p.source = mk.WiFiSource
	p.clients = joinWiFiClients(regs, leases)
	if ok {
		p.rx, p.tx, p.hasRate = rx, tx, true
		// One row per UTC minute (the recorded bucketing key): the row is
		// the running average of the rates seen inside the minute, so a
		// 10 s poll interval rewrites the current minute's row harmlessly.
		b := now.UTC().Truncate(time.Minute)
		if !b.Equal(p.bucket) {
			p.bucket, p.sumRx, p.sumTx, p.samples = b, 0, 0, 0
		}
		p.sumRx += int64(rx)
		p.sumTx += int64(tx)
		p.samples++
		sample = &wanSample{
			at: b,
			rx: p.sumRx / int64(p.samples),
			tx: p.sumTx / int64(p.samples),
		}
	}
	// The baseline updates even on a skipped sample, so the next cycle can
	// compute a rate again.
	p.havePrev = true
	p.prevRx, p.prevTx, p.prevTime = counters.RxBytes, counters.TxBytes, now
	p.mu.Unlock()

	// Database writes. A failure here does not fail the cycle — the router
	// was reachable — but it is logged (and the panels degrade on their
	// own if the queries fail later).
	if sample != nil {
		if err := store.UpsertWanSample(ctx, p.pool, sample.at, sample.rx, sample.tx); err != nil && ctx.Err() == nil {
			slog.Error("wan sample", "err", err)
		}
	}
	for _, l := range leases {
		mac := NormalizeMAC(l.MAC)
		if mac == "" {
			continue
		}
		if err := store.UpsertDevice(ctx, p.pool, mac, l.Hostname, l.AddressForDisplay(), now); err != nil && ctx.Err() == nil {
			slog.Error("device upsert", "err", err)
		}
	}

	slog.Info("mikrotik poll", "ok", true,
		"wifi_clients", len(regs), "leases", len(leases),
		"rx_mbps", fmt.Sprintf("%.1f", p.rxMbps()), "tx_mbps", fmt.Sprintf("%.1f", p.txMbps()))
}

// rateFrom computes the traffic rate in bit/s from the byte-counter delta
// over the elapsed time (§6: "the change in byte counters divided by
// elapsed time"). ok is false when a counter went DOWN — a reset or reboot —
// or when the elapsed time is not positive: the sample is skipped and no
// negative or garbage rate is ever produced.
func rateFrom(prevRx, prevTx int64, cur Counters, elapsed time.Duration) (rx, tx float64, ok bool) {
	if elapsed <= 0 || cur.RxBytes < prevRx || cur.TxBytes < prevTx {
		return 0, 0, false
	}
	secs := elapsed.Seconds()
	return float64(cur.RxBytes-prevRx) * 8 / secs,
		float64(cur.TxBytes-prevTx) * 8 / secs, true
}

// wanSample is one wan_samples row to write.
type wanSample struct {
	at     time.Time
	rx, tx int64
}

// logFail remembers the error for the panels and logs the cycle's one Warn
// line (§6: "router unreachable" with the error detail).
func (p *Poller) logFail(ctx context.Context, err error) {
	p.mu.Lock()
	p.lastErr = err.Error()
	p.mu.Unlock()
	if ctx.Err() == nil {
		slog.Warn("mikrotik poll", "ok", false, "router", "unreachable", "err", err)
	}
}

// snapshot is the copy of the poller state PanelData renders.
type snapshot struct {
	lastPoll time.Time
	lastErr  string
	rx, tx   float64
	hasRate  bool
	res      Resource
	temp     string
	clients  []WifiClient
	publicIP string
	source   string
}

// Snapshot returns the state copy, taken under the mutex.
func (p *Poller) Snapshot() snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return snapshot{
		lastPoll: p.lastPoll, lastErr: p.lastErr,
		rx: p.rx, tx: p.tx, hasRate: p.hasRate,
		res: p.res, temp: p.temp,
		clients: p.clients, publicIP: p.publicIP, source: p.source,
	}
}

// LastErr returns the last poll cycle's error text ("" when the last cycle
// succeeded) — the string the panels show for an unreachable router.
func (p *Poller) LastErr() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastErr
}

// rxMbps/txMbps are the latest good rates for the log line ("—" safe:
// 0.0 before the first delta).
func (p *Poller) rxMbps() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rx / 1e6
}

func (p *Poller) txMbps() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tx / 1e6
}
