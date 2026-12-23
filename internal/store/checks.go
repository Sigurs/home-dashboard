// Check-result queries and check definitions (PLAN.md §6 status checks):
// one row per check run, the latest result per check and the 24 h uptime
// percentage — plus the checks table CRUD, reorder and config seeding that
// make the definitions database-backed (openspec change db-backed-checks).
// Same pattern as the rest of this package: plain functions over a
// *pgxpool.Pool.
package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
)

// CheckResult is one row of check_results. CertExpiresAt is nil for
// non-HTTPS checks. The metrics (openspec change snmp-host-metrics) are nil
// when not read or not reported; MetricsError says why a read failed.
type CheckResult struct {
	Name          string
	CheckedAt     time.Time
	OK            bool
	LatencyMS     int
	Detail        string
	CertExpiresAt *time.Time
	CPUPct        *int
	MemPct        *int
	DiskPct       *int
	DiskName      string // the fullest disk
	DiskDetail    string // every disk, fullest first
	MetricsError  string
}

// InsertCheckResult stores one check run.
func InsertCheckResult(ctx context.Context, pool *pgxpool.Pool, r CheckResult) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO check_results (check_name, checked_at, ok, latency_ms, detail, cert_expires_at,
		                            cpu_pct, mem_pct, disk_pct, disk_name, disk_detail, metrics_error)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''))`,
		r.Name, r.CheckedAt, r.OK, r.LatencyMS, r.Detail, r.CertExpiresAt,
		r.CPUPct, r.MemPct, r.DiskPct, r.DiskName, r.DiskDetail, r.MetricsError)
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
		        COALESCE(detail, ''), cert_expires_at, cpu_pct, mem_pct, disk_pct,
		        COALESCE(disk_name, ''), COALESCE(disk_detail, ''), COALESCE(metrics_error, '')
		 FROM check_results
		 ORDER BY check_name, checked_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]CheckResult)
	for rows.Next() {
		var r CheckResult
		if err := rows.Scan(&r.Name, &r.CheckedAt, &r.OK, &r.LatencyMS, &r.Detail, &r.CertExpiresAt,
			&r.CPUPct, &r.MemPct, &r.DiskPct, &r.DiskName, &r.DiskDetail, &r.MetricsError); err != nil {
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

// Check is one status-check definition (the checks table). Group maps to
// the grp column ("group" is a reserved-ish word in SQL contexts).
type Check struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Target        string `json:"target"`
	Group         string `json:"group"`
	Interval      string `json:"interval"`
	Timeout       string `json:"timeout"`
	ExpectStatus  int    `json:"expect_status"`
	TLSSkipVerify bool   `json:"tls_skip_verify"`
	Private       bool   `json:"private"`
	SNMPEnabled   bool   `json:"snmp_enabled"`
	SNMPHost      string `json:"snmp_host"` // kept while SNMPEnabled is off
	Position      int    `json:"position"`
}

// checkTypes are the only accepted check types (also CHECK'd in the
// database — belt and braces, the same arrangement as todo priorities).
var checkTypes = map[string]bool{"http": true, "tcp": true, "ssh": true}

// validateCheck enforces the check-definition rules: the name is 1–100
// runes (counted after trimming, the ValidateEntry rule; uniqueness is
// enforced by the database constraint and mapped in createCheck/updateCheck),
// the type is http/tcp/ssh, an http target is an http/https URL (the links
// rule — it rejects javascript: and friends), a tcp/ssh target is an
// explicit host:port, interval/timeout parse as durations greater than
// zero, the expect status is 0 (unset) or 100–599, and the SNMP host is a host or host:port,
// required when SNMP is on. Failures wrap ErrInvalidEntry so handlers
// answer 4xx. Validation lives here so every write path is covered.
func validateCheck(c Check) error {
	if n := len([]rune(strings.TrimSpace(c.Name))); n < 1 || n > 100 {
		return fmt.Errorf("%w: name must be 1-100 characters, got %d", ErrInvalidEntry, n)
	}
	if !checkTypes[c.Type] {
		return fmt.Errorf("%w: type must be http, tcp or ssh, got %q", ErrInvalidEntry, c.Type)
	}
	target := strings.TrimSpace(c.Target)
	if c.Type == "http" {
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: http target %q: must be an http or https URL", ErrInvalidEntry, target)
		}
	} else {
		// tcp/ssh need an explicit host:port — a bare host is ambiguous
		// for tcp and meaningless for ssh.
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" || port == "" {
			return fmt.Errorf("%w: %s target %q: must be host:port", ErrInvalidEntry, c.Type, target)
		}
	}
	for _, d := range []struct{ field, value string }{
		{"interval", c.Interval},
		{"timeout", c.Timeout},
	} {
		parsed, err := time.ParseDuration(d.value)
		if err != nil {
			return fmt.Errorf("%w: %s %q: must be a duration", ErrInvalidEntry, d.field, d.value)
		}
		if parsed <= 0 {
			return fmt.Errorf("%w: %s %q: must be greater than 0", ErrInvalidEntry, d.field, d.value)
		}
	}
	if c.ExpectStatus != 0 && (c.ExpectStatus < 100 || c.ExpectStatus > 599) {
		return fmt.Errorf("%w: expect_status must be 0 or 100-599, got %d", ErrInvalidEntry, c.ExpectStatus)
	}
	if err := config.ValidateSNMPTarget(c.SNMPEnabled, c.SNMPHost); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidEntry, err)
	}
	return nil
}

// withCheckDefaults trims the text fields and applies the 30 s / 5 s
// scheduling defaults (the same defaults config.Load applies to the YAML).
func withCheckDefaults(c Check) Check {
	c.Name = strings.TrimSpace(c.Name)
	c.Type = strings.TrimSpace(c.Type)
	c.Target = strings.TrimSpace(c.Target)
	c.Group = strings.TrimSpace(c.Group)
	c.SNMPHost = strings.TrimSpace(c.SNMPHost)
	if c.Interval == "" {
		c.Interval = "30s"
	}
	if c.Timeout == "" {
		c.Timeout = "5s"
	}
	return c
}

// PrepareCheck returns c as it would be stored: trimmed, with the defaults
// applied and validated. It touches no database, so the web UI can also use
// it to test a check that is not saved.
func PrepareCheck(c Check) (Check, error) {
	c = withCheckDefaults(c)
	if err := validateCheck(c); err != nil {
		return Check{}, err
	}
	return c, nil
}

// mapCheckWriteError turns the database's unique-name violation into a
// friendly validation error; anything else passes through unchanged.
func mapCheckWriteError(err error, name string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: check name %q already exists", ErrInvalidEntry, name)
	}
	return err
}

// ListChecks returns all check definitions in manual order (position, then
// id) — the panel and the scheduler's reconciler read through it.
func ListChecks(ctx context.Context, pool *pgxpool.Pool) ([]Check, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, name, type, target, grp, interval, timeout, expect_status,
		        tls_skip_verify, private, snmp_enabled, snmp_host, position
		 FROM checks ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Check
	for rows.Next() {
		var c Check
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Target, &c.Group, &c.Interval,
			&c.Timeout, &c.ExpectStatus, &c.TLSSkipVerify, &c.Private,
			&c.SNMPEnabled, &c.SNMPHost, &c.Position); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCheck inserts a check at the end of the list and returns its new
// row. An empty interval/timeout gets the 30 s / 5 s defaults.
func CreateCheck(ctx context.Context, pool *pgxpool.Pool, c Check) (Check, error) {
	c, err := PrepareCheck(c)
	if err != nil {
		return Check{}, err
	}
	var out Check
	err = pool.QueryRow(ctx, `
		INSERT INTO checks (name, type, target, grp, interval, timeout,
		                      expect_status, tls_skip_verify, private,
		                      snmp_enabled, snmp_host, position)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
			(SELECT COALESCE(MAX(position), -1) + 1 FROM checks))
		RETURNING id, name, type, target, grp, interval, timeout, expect_status,
			tls_skip_verify, private, snmp_enabled, snmp_host, position`,
		c.Name, c.Type, c.Target, c.Group, c.Interval, c.Timeout,
		c.ExpectStatus, c.TLSSkipVerify, c.Private, c.SNMPEnabled, c.SNMPHost,
	).Scan(&out.ID, &out.Name, &out.Type, &out.Target, &out.Group, &out.Interval,
		&out.Timeout, &out.ExpectStatus, &out.TLSSkipVerify, &out.Private,
		&out.SNMPEnabled, &out.SNMPHost, &out.Position)
	if err != nil {
		return Check{}, mapCheckWriteError(err, c.Name)
	}
	return out, nil
}

// UpdateCheck changes one definition (name, type, target, group, interval,
// timeout, expect status, the two flags and the SNMP switch and host). Position is not touched here —
// reordering has its own route.
func UpdateCheck(ctx context.Context, pool *pgxpool.Pool, id int64, c Check) error {
	c, err := PrepareCheck(c)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		UPDATE checks SET name = $1, type = $2, target = $3, grp = $4,
		                  interval = $5, timeout = $6, expect_status = $7,
		                  tls_skip_verify = $8, private = $9,
		                  snmp_enabled = $10, snmp_host = $11
		WHERE id = $12`,
		c.Name, c.Type, c.Target, c.Group, c.Interval, c.Timeout,
		c.ExpectStatus, c.TLSSkipVerify, c.Private, c.SNMPEnabled, c.SNMPHost, id)
	if err != nil {
		return mapCheckWriteError(err, c.Name)
	}
	return nil
}

// DeleteCheck removes one check definition. Its check_results rows are
// deliberately left alone — the 7-day retention job ages them out.
func DeleteCheck(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM checks WHERE id = $1`, id)
	return err
}

// ReorderChecks rewrites position from the given id order, in one
// transaction: either the whole order lands or nothing changes (the shared
// reorder machinery from the links/todos tables).
func ReorderChecks(ctx context.Context, pool *pgxpool.Pool, ids []int64) error {
	return reorder(ctx, pool, "checks", ids, 0)
}

// SeedChecks imports the config file's checks into the checks table at
// startup: insert-only, keyed on name (ON CONFLICT DO NOTHING), each new
// row appended after the existing ones in config order. Stored rows are
// never overwritten — the database is the source of truth after the first
// seed, and restarts are idempotent. A check removed from the config file
// stays in the table (deleting it is done in the UI).
func SeedChecks(ctx context.Context, pool *pgxpool.Pool, checks []config.Check) error {
	for _, c := range checks {
		if _, err := pool.Exec(ctx, `
			INSERT INTO checks (name, type, target, grp, interval, timeout,
				expect_status, tls_skip_verify, private, snmp_enabled, snmp_host, position)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
				(SELECT COALESCE(MAX(position), -1) + 1 FROM checks))
			ON CONFLICT (name) DO NOTHING`,
			c.Name, c.Type, c.Target, c.Group, c.Interval, c.Timeout,
			c.ExpectStatus, c.TLSSkipVerify, c.Private, c.SNMPEnabled, c.SNMPHost); err != nil {
			return fmt.Errorf("seed check %q: %w", c.Name, err)
		}
	}
	return nil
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
