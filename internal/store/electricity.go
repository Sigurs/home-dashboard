// Electricity price queries (PLAN.md §6): the 15-minute spot prices and
// their upsert. Same pattern as the rest of this package: plain functions
// over a *pgxpool.Pool.
package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Price is one 15-minute spot price slot. PriceEURMWh excludes VAT (§6):
// the dashboard computes VAT and the supplier margin at display time.
type Price struct {
	StartsAt    time.Time
	PriceEURMWh float64
}

// UpsertPrices inserts or updates price slots in one statement. ON CONFLICT
// DO UPDATE keyed on starts_at (the primary key) makes fetching the same
// data twice harmless (§6): the second write just replaces the price of the
// slot that already exists.
func UpsertPrices(ctx context.Context, pool *pgxpool.Pool, prices []Price) error {
	if len(prices) == 0 {
		return nil
	}
	// Build one multi-row INSERT: ($1, $2), ($3, $4), … The fetcher caps the
	// response at 1 MiB, so the row count stays far below Postgres' parameter
	// limit.
	var sb strings.Builder
	sb.WriteString(`INSERT INTO electricity_prices (starts_at, price_eur_mwh_novat) VALUES `)
	args := make([]any, 0, len(prices)*2)
	for i, p := range prices {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "($%d, $%d)", i*2+1, i*2+2)
		args = append(args, p.StartsAt, p.PriceEURMWh)
	}
	// EXCLUDED refers to the row the INSERT would have inserted; on conflict
	// its price replaces the stored one.
	sb.WriteString(` ON CONFLICT (starts_at) DO UPDATE SET price_eur_mwh_novat = EXCLUDED.price_eur_mwh_novat`)
	if _, err := pool.Exec(ctx, sb.String(), args...); err != nil {
		return fmt.Errorf("upsert electricity prices: %w", err)
	}
	return nil
}

// PricesBetween returns the slots with starts_at in [start, end), ordered by
// time. The panel uses it for the whole today+tomorrow range in one query.
func PricesBetween(ctx context.Context, pool *pgxpool.Pool, start, end time.Time) ([]Price, error) {
	rows, err := pool.Query(ctx,
		`SELECT starts_at, price_eur_mwh_novat FROM electricity_prices
		 WHERE starts_at >= $1 AND starts_at < $2 ORDER BY starts_at`, start, end)
	if err != nil {
		return nil, fmt.Errorf("query electricity prices: %w", err)
	}
	defer rows.Close()
	var out []Price
	for rows.Next() {
		var p Price
		if err := rows.Scan(&p.StartsAt, &p.PriceEURMWh); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
