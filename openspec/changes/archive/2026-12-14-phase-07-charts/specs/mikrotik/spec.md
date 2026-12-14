# Spec Delta

## MODIFIED Requirements

### Requirement: Four server-rendered panels

The index page SHALL render, server-side with html/template only and
precomputed display strings (the `checks`/`electricity` `PanelData` pattern):

- **Internet**: the current rx/tx rates in Mbit/s with one decimal, the
  public IP (CIDR prefix stripped) and a 24 h SVG area chart of the rx and tx
  rates from `wan_samples` (rx in cyan, tx in magenta per §8, applied through
  CSS classes because SVG `fill` cannot use `var()`), scaled to the maximum
  rate in the window with a floor so quiet data is not amplified. The chart
  geometry is numbers-only (the `web.SVGDoc` contract). With fewer than two
  sample rows in the window the chart is replaced by an empty-state message.
- **Wifi clients**: the joined table described in the wifi requirement.
- **Router health**: model (`board-name`), RouterOS `version`, uptime (the
  raw `1d7h44m20s`-style value formatted for humans), `cpu-load`, memory
  free/total (raw byte-count strings rendered human-readable) and the
  temperature when the health menu provides one (name varies — matched by
  containing "temperature"; absent → the row is omitted).
- **New devices**: the collapsible list described in the device-tracking
  requirement.

#### Scenario: panels render with fixture data

- **WHEN** the index page is rendered with a reachable poller
- **THEN** the Internet panel shows rates in Mbit/s and the public IP, the
  wifi table is sorted with a count, the health panel shows model, version,
  uptime, cpu-load and memory, and the new-devices list shows the fresh
  devices

#### Scenario: missing temperature omits the row

- **WHEN** the health list contains no entry whose name contains
  "temperature"
- **THEN** the health panel renders without a temperature row

#### Scenario: WAN chart with enough samples

- **WHEN** `wan_samples` holds at least two rows in the last 24 h and the
  index page is rendered
- **THEN** the Internet panel contains an SVG area chart with rx and tx area
  elements

#### Scenario: WAN chart without samples

- **WHEN** `wan_samples` holds fewer than two rows in the last 24 h
- **THEN** the Internet panel renders an empty-state message instead of a
  chart, and the page still returns 200