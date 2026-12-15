# home-dashboard

A single-page home dashboard: short links, bookmarks, status checks,
electricity prices and MikroTik router panels. See `PLAN.md` for the full
plan. Everything runs in containers through `build.sh` — no Go toolchain or
other dependency is ever installed on the host.

## Setup

### Local test stack (no secrets needed)

```
./build.sh up
```

builds and starts the compose stack: the dashboard, Postgres 18, and
`mockapi` — a test double for the MikroTik REST API and the spot-price API —
so the page shows live data without a router or an API key. The dashboard
mounts `config.compose.yaml` (dummy credentials, mockapi endpoints). Open
<http://localhost:8080>; stop with `./build.sh down`.

Optional: `SEARXNG_URL=http://your-searxng ./build.sh up` enables the search
box's web-search fallback (unset → Enter with no local match does nothing;
no third-party requests).

### Real deployment

1. Copy the example config and adapt it (see the reference below):

   ```
   cp config.example.yaml config.yaml
   ```

2. Provide the two secrets as environment variables — `DATABASE_URL` and
   `MIKROTIK_PASSWORD` (`.env.example` lists the names; values are expanded
   from the environment at startup and never stored in the config file).
   Keeping them in a gitignored `.env.local` works:

   ```
   set -a; . ./.env.local; set +a
   ```

3. Build the image: `./build.sh image` (tags it
   `home-dashboard:$(cat VERSION)`).

4. Run it with the config mounted and the variables passed through
   (`-e NAME` forwards the caller's environment):

   ```
   podman run -d --name home-dashboard -p 8080:8080 \
     -v ./config.yaml:/config.yaml:ro \
     -e DATABASE_URL -e MIKROTIK_PASSWORD \
     --read-only --cap-drop=ALL --security-opt=no-new-privileges:true \
     home-dashboard:$(cat VERSION)
   ```

The container is hardened for production use: distroless runtime image,
non-root user (the image sets `USER 65532`), read-only filesystem, no
capabilities, no new privileges — the last three come from the run flags
above, not from the image itself.

### Owner's local deployment (compose)

`compose.deploy.yaml` + `config.deploy.yaml` run the dashboard against the
REAL MikroTik router, the owner's SearXNG instance and the real spot-price
API — no mockapi. They are a separate stack from the test one above: its
own compose project (`home-dashboard-deploy`, so the test stack's commands
can never touch its containers), its own data volume and image tag — and it
binds the same host port 8080, so run one stack at a time.

Secrets live in the gitignored `.env.local` (`MIKROTIK_URL`,
`MIKROTIK_USERNAME`, `MIKROTIK_PASSWORD`, optionally `SEARXNG_URL`);
source it yourself, then:

```
set -a; . ./.env.local; set +a
./build.sh deploy        # up -d --build  → http://localhost:8080
./build.sh deploy-down   # stop
```

`./build.sh deploy` warns (without printing values) if the MikroTik
variables are unset. Two things to know:

- `MIKROTIK_URL` must be the host only, with NO `/rest` suffix (e.g.
  `https://192.168.88.1`) — the client appends `/rest/...` itself.
- `config.deploy.yaml` sets `insecure_skip_verify: true` because home
  routers usually ship a self-signed certificate. For real verification,
  set it to `false` and point `ca_file` at your router's CA.

## Configuration

`config.yaml` keys, with the defaults `internal/config` applies when a key
is absent. `${VAR}` references are expanded from the environment at startup
(unset variables expand to the empty string).

| Key | Default | Meaning |
| --- | --- | --- |
| `listen` | `:8080` | HTTP listen address. |
| `database_url` | — (required) | Postgres connection string, e.g. `"${DATABASE_URL}"`. Startup fails when empty. |
| `timezone` | `Europe/Helsinki` | IANA zone for the electricity panel's "today" and DST handling. |
| `websearch_url` | empty (no web search) | SearXNG base URL for the search fallback, e.g. `"${SEARXNG_URL}"`. When set, must be an http/https URL. |
| `mikrotik.base_url` | `https://192.168.88.1` | Router REST API base URL. |
| `mikrotik.user` | `dashboard` | The read-only API user (see below). |
| `mikrotik.password` | — | e.g. `"${MIKROTIK_PASSWORD}"`. |
| `mikrotik.insecure_skip_verify` | `false` | Skip TLS verification (self-signed certificates). |
| `mikrotik.ca_file` | empty | Path to the router's CA certificate; wins over `insecure_skip_verify` when both are set. |
| `mikrotik.wan_interface` | `ether1` | Interface the WAN rates are read from. |
| `mikrotik.wifi_source` | `wifi` | Which wifi table to read: `wifi`, `wireless` or `capsman`. |
| `mikrotik.poll_interval` | `10s` | Router poll cycle (duration string). |
| `electricity.url` | `https://api.spot-hinta.fi/TodayAndDayForward` | Spot-price endpoint. |
| `electricity.vat_percent` | `25.5` | VAT added to the no-tax price for display. |
| `electricity.margin_c_per_kwh` | `0` | Margin in c/kWh added for display. |
| `electricity.cheap_below` | `5.0` | Displayed price at or below this (c/kWh) is "cheap". Must be below `expensive_above`. |
| `electricity.expensive_above` | `15.0` | Displayed price at or above this (c/kWh) is "expensive". |
| `electricity.windows` | `["1h", "3h"]` | Durations of the cheapest-windows table. |
| `checks` | — | Status-check targets (list, see below). |

Each `checks` entry:

| Key | Default | Meaning |
| --- | --- | --- |
| `name` | — (required) | Unique display name. |
| `type` | — (required) | `http`, `tcp` or `ssh`. |
| `target` | — (required) | URL (http), `host:port` (tcp) or `host:port` (ssh). |
| `group` | empty | Optional panel group heading. |
| `interval` | `30s` | Time between runs. |
| `timeout` | `5s` | Per-run timeout. |
| `expect_status` | `0` | http only: an extra status counted healthy on top of the 200–399 range. |
| `tls_skip_verify` | `false` | http only: skip certificate verification. |
| `private` | `false` | Blur the check's name until clicked (same reveal as the public IP and MACs) — for names that are sensitive on a shared screen. Status, latency and uptime stay visible. |

## build.sh

| Command | What it does |
| --- | --- |
| `tidy` | `go mod tidy` — the only command that writes to the project. |
| `lint` | `gofmt -l` and `go vet` in the pinned golang container. |
| `test` | `go test -race -count=1 ./...` via the compose test profile (starts the `db` service; the integration tests need it, everything else runs without a database). |
| `image` | builds the `dashboard` and `mockapi` images; fails if either is 30 MB or larger. |
| `scan` | Trivy (pinned by digest, container only): `trivy fs` on the project with a read-only mount and the database cache in a named volume, then `podman save` + `trivy image --input` for each built image — no container socket. Exits 1 on any CRITICAL/HIGH finding. |
| `up` | `compose up -d --build` (the local test stack). |
| `down` | `compose down`. |
| `logs` | follow the compose logs. |
| `smoke` | `up`, wait for `/healthz` (120 s budget), run the five PLAN.md §10 checks with curl against localhost, then `down` — even when a check fails. Each check prints PASS/FAIL. |
| `all` | `lint test image scan smoke`, in order; stops at the first failure. |
| `deploy` | the owner's local deployment (`compose.deploy.yaml` — real router + SearXNG, no mockapi). Source `.env.local` first; warns if the MikroTik variables are unset. |
| `deploy-down` | stop the deployment stack. |

## The about page and licenses

`/about` shows the app version — injected at image build time from the
`VERSION` file via `-ldflags -X` (a plain `go run`/`go test` build shows
`dev`) — and the license list of every module linked into the binary, plus
the Go standard library and the vendored SortableJS. Each entry expands its
full license text with a plain `<details>` element (no JavaScript).

The list is generated at build time: `go generate ./...` runs
`tools/genlicenses`, which writes `internal/about/licenses.json` (generated
and gitignored — never committed) and the binary embeds it. Every
`build.sh` path (lint, test, image) runs the generation first, so a bare
checkout works.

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
## License

Licensed under the [Apache License 2.0](LICENSE). Redistributions and
derivative works must keep the attribution in [NOTICE](NOTICE).
