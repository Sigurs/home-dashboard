# Spec Delta

## MODIFIED Requirements

### Requirement: Wifi clients joined with DHCP leases

The wifi clients panel SHALL join the registration-table entries to the
DHCP leases by MAC address and display one row per registration entry. The
display name SHALL be the lease `comment` when set, else the lease
`host-name`, else the MAC address. Rows SHALL be sorted by name. The
signal, rate, uptime and band columns SHALL be filled from the fields the
configured `wifi_source` provides (per the field reference; a source without
a field renders "—"). The dynamic lease's assigned address SHALL come from
`address` with an `active-address` fallback. The panel SHALL show a count of
the clients in the section heading.

#### Scenario: names resolve comment over host-name over MAC

- **WHEN** a registration entry matches a lease that has a comment, another
  matches a lease with only a host-name, and a third matches no lease
- **THEN** the rows display the comment, the host-name and the MAC address
  respectively, sorted by that name

#### Scenario: count is shown

- **WHEN** the wifi panel renders with N registration entries
- **THEN** the section shows the count N
