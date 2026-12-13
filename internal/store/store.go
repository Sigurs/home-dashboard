// Package store owns the Postgres connection, the migration runner and the
// retention job (PLAN.md §5).
package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/migrations"
)

// Connect opens a connection pool to url and checks it with a ping, so a
// bad URL or an unreachable server fails here instead of at first use.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: ping: %w", err)
	}
	return pool, nil
}

// Migrate applies every embedded migration whose number is higher than the
// version stored in the database, each in its own transaction. That is the
// whole migration machinery (PLAN.md §5): no library, ~40 lines.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	// The runner owns schema_migrations: it must read the stored version
	// before any migration file runs, so the table cannot come from a file.
	if _, err := pool.Exec(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version int PRIMARY KEY)`); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	var current int
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("migrations: reading version: %w", err)
	}

	all, err := migrations.All()
	if err != nil {
		return err
	}
	for _, m := range all {
		if m.Version <= current {
			continue // already applied
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("migrations: %s: %w", m.Name, err)
		}
		// The migration and its version row commit together, so a failed
		// migration can never leave the version claiming it ran.
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migrations: %s: %w", m.Name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, m.Version); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migrations: %s: %w", m.Name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("migrations: %s: %w", m.Name, err)
		}
		slog.Info("migration applied", "migration", m.Name, "version", m.Version)
	}
	return nil
}

// Retention limits from PLAN.md §2.
const (
	checkResultsMaxAge = 7 * 24 * time.Hour
	wanSamplesMaxAge   = 7 * 24 * time.Hour
	pricesMaxAge       = 90 * 24 * time.Hour
)

// Purge deletes rows older than the retention limits: check_results and
// wan_samples after 7 days, electricity_prices after 90 days. Devices are
// never deleted — first_seen/last_seen are the device history.
func Purge(ctx context.Context, pool *pgxpool.Pool) error {
	deletes := []struct {
		table string
		sql   string
	}{
		{"check_results", `DELETE FROM check_results WHERE checked_at < now() - ($1::interval)`},
		{"wan_samples", `DELETE FROM wan_samples WHERE sampled_at < now() - ($1::interval)`},
		{"electricity_prices", `DELETE FROM electricity_prices WHERE starts_at < now() - ($1::interval)`},
	}
	ages := []time.Duration{checkResultsMaxAge, wanSamplesMaxAge, pricesMaxAge}
	for i, d := range deletes {
		if _, err := pool.Exec(ctx, d.sql, ages[i].String()); err != nil {
			return fmt.Errorf("retention: %s: %w", d.table, err)
		}
	}
	return nil
}

// StartRetention runs the retention job in a goroutine: it purges immediately
// and then once per hour until ctx — the server's shared shutdown context —
// is cancelled, at which point the goroutine returns.
func StartRetention(ctx context.Context, pool *pgxpool.Pool) {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := Purge(ctx, pool); err != nil && ctx.Err() == nil {
				slog.Error("retention", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
