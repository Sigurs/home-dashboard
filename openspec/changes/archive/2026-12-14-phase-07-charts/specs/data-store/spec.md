# Spec Delta

## ADDED Requirements

### Requirement: Chart history queries

The store SHALL provide two read queries for the phase-7 charts, each a
single query whose rows the caller slices in Go (the `PricesBetween`
pattern):

- `WanSamplesSince(ctx, pool, since)`: the `wan_samples` rows with
  `sampled_at` at or after `since`, ordered by `sampled_at` ascending —
  the WAN 24 h area chart's data.
- `RecentCheckLatencies(ctx, pool, since, limit)`: for every check with a
  row at or after `since`, its most recent `limit` latencies (ms), ordered
  oldest first per check — the per-check latency sparklines' data. Checks
  without rows in the window are absent from the result.

#### Scenario: wan samples window

- **WHEN** `wan_samples` holds rows inside and outside the window
- **THEN** `WanSamplesSince` returns exactly the rows at or after `since`,
  oldest first

#### Scenario: recent latencies are capped per check

- **WHEN** a check has more rows in the window than `limit`
- **THEN** `RecentCheckLatencies` returns exactly the newest `limit`
  latencies for that check, oldest first, and checks without rows in the
  window are absent