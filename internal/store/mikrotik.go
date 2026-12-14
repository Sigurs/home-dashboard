// MikroTik queries (PLAN.md §6): the 1-minute WAN average rows and the DHCP
// device bookkeeping. Same pattern as the rest of this package: plain
// functions over a *pgxpool.Pool.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// UpsertWanSample stores one 1-minute-average WAN row. sampled_at is the
// minute bucket (the poller truncates to the minute); ON CONFLICT DO UPDATE
// keyed on the primary key makes the poller's per-cycle running-average
// rewrite of the current minute's row harmless.
func UpsertWanSample(ctx context.Context, pool *pgxpool.Pool, sampledAt time.Time, rxBps, txBps int64) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO wan_samples (sampled_at, rx_bps, tx_bps) VALUES ($1, $2, $3)
		 ON CONFLICT (sampled_at) DO UPDATE SET rx_bps = EXCLUDED.rx_bps, tx_bps = EXCLUDED.tx_bps`,
		sampledAt, rxBps, txBps)
	if err != nil {
		return fmt.Errorf("upsert wan sample: %w", err)
	}
	return nil
}

// WanSample is one row of wan_samples.
type WanSample struct {
	At    time.Time
	RxBps int64
	TxBps int64
}

// WanSamplesSince returns the wan_samples rows with sampled_at at or after
// since, oldest first — the phase-7 24 h area chart's data in one query.
func WanSamplesSince(ctx context.Context, pool *pgxpool.Pool, since time.Time) ([]WanSample, error) {
	rows, err := pool.Query(ctx,
		`SELECT sampled_at, rx_bps, tx_bps FROM wan_samples
		 WHERE sampled_at >= $1 ORDER BY sampled_at`, since)
	if err != nil {
		return nil, fmt.Errorf("wan samples since: %w", err)
	}
	defer rows.Close()
	var out []WanSample
	for rows.Next() {
		var s WanSample
		if err := rows.Scan(&s.At, &s.RxBps, &s.TxBps); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Device is one row of devices.
type Device struct {
	MAC          string
	Hostname     string
	Address      string
	FirstSeen    time.Time
	LastSeen     time.Time
	Acknowledged bool
}

// UpsertDevice records one DHCP lease MAC (PLAN.md §6): a new MAC is inserted
// with first_seen and last_seen set to at; an existing MAC gets last_seen and
// — when the lease provides them — a refreshed hostname and address. The
// acknowledged flag and first_seen are NEVER touched by an upsert, so an
// acknowledgement survives every later poll. Empty hostname/address leave the
// stored values alone (COALESCE over NULLIF).
func UpsertDevice(ctx context.Context, pool *pgxpool.Pool, mac, hostname, address string, at time.Time) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO devices (mac, hostname, address, first_seen, last_seen)
		 VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), $4, $4)
		 ON CONFLICT (mac) DO UPDATE SET
		 	last_seen = EXCLUDED.last_seen,
		 	hostname = COALESCE(NULLIF(EXCLUDED.hostname, ''), devices.hostname),
		 	address = COALESCE(NULLIF(EXCLUDED.address, ''), devices.address)`,
		mac, hostname, address, at)
	if err != nil {
		return fmt.Errorf("upsert device: %w", err)
	}
	return nil
}

// ListNewDevices returns the devices that count as NEW (§6): unacknowledged
// and first seen within the last 7 days, newest first.
func ListNewDevices(ctx context.Context, pool *pgxpool.Pool) ([]Device, error) {
	rows, err := pool.Query(ctx,
		`SELECT mac, COALESCE(hostname, ''), COALESCE(address, ''), first_seen, last_seen,
		        COALESCE(acknowledged, false)
		 FROM devices
		 WHERE NOT COALESCE(acknowledged, false)
		   AND first_seen > now() - interval '7 days'
		 ORDER BY first_seen DESC`)
	if err != nil {
		return nil, fmt.Errorf("list new devices: %w", err)
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.MAC, &d.Hostname, &d.Address, &d.FirstSeen, &d.LastSeen, &d.Acknowledged); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AckDevice acknowledges one device by MAC; it reports whether a row matched
// (false → the handler answers 404).
func AckDevice(ctx context.Context, pool *pgxpool.Pool, mac string) (bool, error) {
	tag, err := pool.Exec(ctx, `UPDATE devices SET acknowledged = true WHERE mac = $1`, mac)
	if err != nil {
		return false, fmt.Errorf("acknowledge device: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
