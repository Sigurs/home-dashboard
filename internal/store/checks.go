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
