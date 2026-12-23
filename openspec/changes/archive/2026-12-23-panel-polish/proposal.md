# Proposal

## Why

The Router health panel is no longer worth its space: its most important values are available through
the optional SNMP host metrics of the status checks. Removing it lets Internet move up beside the
panels that are looked at most. "Electricity" is also a vague title for a panel about prices.

## What Changes

- The panel "Electricity" is titled "Electricity cost". The summary tile, fragment name and config
  keys stay.
- The Router health panel is removed, and `/fragment/health` answers 404.
- Internet takes the place of Router health. Wifi clients moves up into the old place of Internet and
  spans two rows, so no hole is left. In narrow windows the order stays Internet, Wifi clients, New
  devices.
- The router is no longer asked for `/rest/system/resource` and `/rest/system/health`, which only that
  panel used. A failure of those requests can therefore no longer mark the router as unreachable.

What happens to the values of the removed panel:

| Value | After this change |
|---|---|
| CPU load, memory | SNMP host metrics, as percentages, if a status check for the router has SNMP on |
| Model, RouterOS version, uptime, temperature | No longer shown |

The uptime percentage on a status check is the availability of the check, not the router's uptime.

Out of scope: new SNMP metrics, setting up SNMP or a status check for the router, `/healthz` and the
`healthcheck` subcommand, the reusable theme (its `chip` icon stays although the page no longer uses it).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mikrotik`: the health panel and the two system requests go.
- `dashboard-server`: the page and the fragment set lose router health; the placement of the router
  panels is specified.
- `electricity`: the panel title.
- `build-pipeline`: the mock API and the smoke check lose the health data and fragment.

## Impact

- `web/templates` (`health.html` deleted, `index.html`, `electricity.html`), `web/static/app.css`,
  `internal/links`, `internal/mikrotik` with its fixtures, `build.sh`, `README.md`, `NOTES.md`,
  `PLAN.md`, and tests.
- No dependency, database, configuration or theme change. The router user needs no new permission.
