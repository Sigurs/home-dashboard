// The spot-price fetcher (§6): one GET per cycle against the configured
// URL, an upsert into electricity_prices, and the 30-minute scheduler that
// runs it on the server's shared context.
package electricity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// fetchInterval: prices are fetched on startup and then every 30 minutes
// (§6). Tomorrow's prices appear early in the afternoon, Finnish time, so
// the 30-minute schedule picks them up.
const fetchInterval = 30 * time.Minute

// fetchTimeout bounds one fetch cycle (the API is normally fast; this only
// stops a hung connection from tying up the goroutine).
const fetchTimeout = 10 * time.Second

// maxResponseBytes caps the response body before parsing — the bounds check
// that keeps a broken or hostile response from exhausting memory. The real
// response is a few KB (today + tomorrow ≈ 200 slots).
const maxResponseBytes = 1 << 20

// userAgent is the fixed User-Agent the API expects (§6).
const userAgent = "home-dashboard"

// apiItem is one element of the spot-hinta.fi JSON array, verified on
// 2026-12-13 (§6). Prices are EUR/kWh; PriceWithTax includes 25.5 % VAT but
// is ignored — the dashboard stores PriceNoTax and computes VAT itself.
type apiItem struct {
	Rank         int     `json:"Rank"`
	DateTime     string  `json:"DateTime"`
	PriceNoTax   float64 `json:"PriceNoTax"`
	PriceWithTax float64 `json:"PriceWithTax"`
}

// parseResponse turns the API's JSON array into store rows: PriceNoTax
// (EUR/kWh) × 1000 → EUR/MWh, no VAT. DateTime strings carry UTC offsets
// ("2026-12-13T00:00:00+02:00"); time.RFC3339 parses them as INSTANTS —
// the offset is part of the value, so the same moment parses the same
// whatever notation the API used (winter +02:00, summer +03:00). Items with
// an unparseable timestamp are skipped; an empty or fully unusable response
// is an error.
func parseResponse(body []byte) ([]store.Price, error) {
	var items []apiItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("electricity: parsing response: %w", err)
	}
	if len(items) == 0 {
		return nil, errors.New("electricity: empty response")
	}
	out := make([]store.Price, 0, len(items))
	for _, it := range items {
		at, err := time.Parse(time.RFC3339, it.DateTime)
		if err != nil {
			continue // skip entries with an unusable timestamp
		}
		out = append(out, store.Price{StartsAt: at, PriceEURMWh: it.PriceNoTax * 1000})
	}
	if len(out) == 0 {
		return nil, errors.New("electricity: no usable slots in response")
	}
	return out, nil
}

// FetchOne runs one fetch cycle: GET cfg.URL, parse, upsert. It returns the
// number of slots stored. On any failure it returns an error and leaves the
// stored data untouched (§6: keep showing cached data when a fetch fails).
func FetchOne(ctx context.Context, pool *pgxpool.Pool, cfg config.Electricity) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		return 0, fmt.Errorf("electricity: building request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	// Never follow redirects: strictly GET the configured URL only
	// (same concern as the phase-4 status checkers). A 3xx lands in the
	// status check below and is logged as a failure.
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("electricity: fetching %s: %w", cfg.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("electricity: %s answered %s", cfg.URL, resp.Status)
	}

	// LimitReader caps what a hostile or broken response can make us read.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, fmt.Errorf("electricity: reading response: %w", err)
	}
	prices, err := parseResponse(body)
	if err != nil {
		return 0, err
	}
	if err := store.UpsertPrices(ctx, pool, prices); err != nil {
		return 0, err
	}
	return len(prices), nil
}

// Start runs the price fetcher in a goroutine on the shared context: fetch
// on startup, then every 30 minutes (§6), until ctx — the server's shutdown
// context — is cancelled, the same pattern as the retention job and the
// check scheduler. One log line per cycle (ok, item count, error); a failed
// fetch only logs, the cached data stays (§6).
func Start(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) {
	go func() {
		ticker := time.NewTicker(fetchInterval)
		defer ticker.Stop()
		for {
			n, err := FetchOne(ctx, pool, cfg.Electricity)
			if err != nil {
				// A cancelled context (shutdown) is the expected failure.
				if ctx.Err() == nil {
					slog.Warn("electricity fetch", "ok", false, "err", err)
				}
			} else {
				slog.Info("electricity fetch", "ok", true, "items", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
