# Spec Delta

## MODIFIED Requirements

### Requirement: Status checks panel

The index page SHALL render a server-side status checks section: for every
configured check, the dot, the name, the last latency, the uptime percentage
over the last 24 h computed from `check_results`, and a latency sparkline —
a small SVG polyline of the check's most recent results (the recorded
window: the last 24 results within 24 h, oldest first). Checks with a
`group` SHALL be rendered under that group; ungrouped checks SHALL be
rendered without a group heading. A check with no results in the window
renders "—" metrics and no sparkline. The sparkline geometry is
numbers-only (the `web.SVGDoc` contract).

#### Scenario: uptime percentage

- **WHEN** `check_results` holds 3 ok and 1 down result for a check within
  the last 24 h
- **THEN** the panel shows 75.0% uptime for that check

#### Scenario: grouped checks

- **WHEN** checks carry `group` values
- **THEN** the panel renders one heading per group with its checks, and a
  heading-less group for the ungrouped checks

#### Scenario: sparkline renders with results

- **WHEN** a check has at least two result rows within the sparkline window
- **THEN** its row contains an SVG sparkline of those latencies

#### Scenario: sparkline without enough results

- **WHEN** a check has fewer than two result rows in the sparkline window
- **THEN** its row renders "—" metrics (when it has no result at all) and no
  sparkline element