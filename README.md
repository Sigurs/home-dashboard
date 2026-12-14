# home-dashboard

A single-page home dashboard: short links, bookmarks, status checks,
electricity prices and MikroTik router panels. See `PLAN.md` for the full
plan; this README grows phase by phase (setup, the config reference and
`build.sh` usage arrive with phase 8).

## MikroTik: the read-only API user

The dashboard talks to the router over its REST API using a dedicated
read-only user — never an admin account. Create it in the router's terminal
(New Terminal) with these two commands:

```
/user group add name=dashboard policy=read,api,rest-api
/user add name=dashboard group=dashboard password=…
```

> **Check against the docs.** These commands are from the plan, not verified
> against the RouterOS manual for your RouterOS version — confirm the group
> name, the policy and the command syntax in the MikroTik documentation
> before relying on them.

What the policy grants:

- `read` — read every setting (system resource, health, interfaces, DHCP
  leases, the wifi registration table).
- `api` — use the API service.
- `rest-api` — use the REST endpoints under `/rest/...`, the only thing the
  dashboard calls.

The dashboard only ever sends GET requests to the configured `base_url`;
it cannot change anything on the router. Put the user and password in
`config.yaml` under `mikrotik:` (see `config.example.yaml`); with HTTPS and
a self-signed certificate, set `insecure_skip_verify: true` or point
`ca_file` at the router's certificate.
