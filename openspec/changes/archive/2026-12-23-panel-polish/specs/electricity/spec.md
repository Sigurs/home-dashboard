# Spec Delta

## MODIFIED Requirements

### Requirement: Electricity panel

The index page SHALL render a server-side electricity section, titled
"Electricity cost" in its heading and accessible name, built by
`electricity.PanelData(ctx, pool, cfg)`: the current price big and coloured
with its label, today's average/min/max, the today+tomorrow SVG bar chart
(one bar per 15-minute slot, now marker, midnight line) and the cheapest
windows. Prices SHALL be displayed in the configured timezone, loaded with
stdlib `time` and `_ "time/tzdata"`.

#### Scenario: panel with data

- **WHEN** `electricity_prices` holds slots around now
- **THEN** the section is titled "Electricity cost" and shows the current
  price with label, today's
  avg/min/max, the chart and the cheapest windows

#### Scenario: no data

- **WHEN** `electricity_prices` is empty
- **THEN** the section shows "no data" and the rest of the page works
