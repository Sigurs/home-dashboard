// Check-result queries (PLAN.md §6 status checks): one row per check run,
// the latest result per check and the 24 h uptime percentage. Same pattern
// as the rest of this package: plain functions over a *pgxpool.Pool.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckResult is one row of check_results. CertExpiresAt is nil for
// non-HTTPS checks.
type CheckResult struct {
	Name          string
	CheckedAt     time.Time
	OK            bool
	LatencyMS     int
	Detail        string
	CertExpiresAt *time.Time
}

// InsertCheckResult stores one check run.
func InsertCheckResult(ctx context.Context, pool *pgxpool.Pool, r CheckResult) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO check_results (check_name, checked_at, ok, latency_ms, detail, cert_expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		r.Name, r.CheckedAt, r.OK, r.LatencyMS, r.Detail, r.CertExpiresAt)
	if err != nil {
		return fmt.Errorf("insert check result: %w", err)
	}
	return nil
}

// LatestCheckResults returns the newest result of every check that has any
// row, keyed by check name. DISTINCT ON keeps one row per check: the
// ORDER BY decides which row "first" means.
func LatestCheckResults(ctx context.Context, pool *pgxpool.Pool) (map[string]CheckResult, error) {
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT ON (check_name)
		        check_name, checked_at, COALESCE(ok, false), COALESCE(latency_ms, 0),
		        COALESCE(detail, ''), cert_expires_at
		 FROM check_results
		 ORDER BY check_name, checked_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]CheckResult)
	for rows.Next() {
		var r CheckResult
		if err := rows.Scan(&r.Name, &r.CheckedAt, &r.OK, &r.LatencyMS, &r.Detail, &r.CertExpiresAt); err != nil {
			return nil, err
		}
		out[r.Name] = r
	}
	return out, rows.Err()
}

// RecentCheckLatencies returns, per check with a row at or after since, the
// newest limit latencies in ms — the phase-7 sparklines' data. The window
// function keeps the cap in the database (one query); Go re-orders each
// check's slice oldest-first, because the query answers newest-first for
// the row_number. Checks without a row in the window are absent.
func RecentCheckLatencies(ctx context.Context, pool *pgxpool.Pool, since time.Time, limit int) (map[string][]int, error) {
	rows, err := pool.Query(ctx,
		`SELECT check_name, latency_ms FROM (
		        SELECT check_name, COALESCE(latency_ms, 0) AS latency_ms,
			       row_number() OVER (PARTITION BY check_name ORDER BY checked_at DESC) AS rn
		        FROM check_results
		        WHERE checked_at >= $1
	        ) recent
		 WHERE rn <= $2
		 ORDER BY check_name, rn`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("recent check latencies: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]int)
	for rows.Next() {
		var name string
		var ms int
		if err := rows.Scan(&name, &ms); err != nil {
			return nil, err
		}
		out[name] = append(out[name], ms)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Newest-first from the query → oldest-first for the sparkline.
	for _, lats := range out {
		for i, j := 0, len(lats)-1; i < j; i, j = i+1, j-1 {
			lats[i], lats[j] = lats[j], lats[i]
		}
	}
	return out, nil
}

// Uptime24h returns, per check, the percentage of ok results among the rows
// of the last 24 hours. Checks without a row in the window are absent.
func Uptime24h(ctx context.Context, pool *pgxpool.Pool) (map[string]float64, error) {
	rows, err := pool.Query(ctx,
		`SELECT check_name, count(*) FILTER (WHERE ok) * 100.0 / count(*)
		 FROM check_results
		 WHERE checked_at > now() - interval '24 hours'
		 GROUP BY check_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]float64)
	for rows.Next() {
		var name string
		var pct float64
		if err := rows.Scan(&name, &pct); err != nil {
			return nil, err
		}
		out[name] = pct
	}
	return out, rows.Err()
}
