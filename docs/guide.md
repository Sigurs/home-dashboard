# Setup and reference

How to run, configure and build home-dashboard. For what it is, see the
[README](../README.md); for the full plan, see [PLAN.md](../PLAN.md). Everything
runs in containers through `build.sh` — no Go toolchain or other dependency is
ever installed on the host.

## Setup

### Local test stack (no secrets needed)

```
./build.sh up
```

builds and starts the compose stack: the dashboard, Postgres 18, `mockapi` —
a test double for the MikroTik REST API and the spot-price API — and `snmpd`,
an SNMP agent with dummy credentials,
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

   For [host metrics](#host-metrics-over-snmp), also set `SNMP_USERNAME`,
   `SNMP_AUTH_PASSPHRASE` and `SNMP_PRIV_PASSPHRASE`, and add
   `-e SNMP_USERNAME -e SNMP_AUTH_PASSPHRASE -e SNMP_PRIV_PASSPHRASE` to the
   command in step 4. For the [pull request panel](#github-pull-requests), set
   `GITHUB_TOKEN` and add `-e GITHUB_TOKEN`.

3. Build the image: `./build.sh image` (tags it
   `home-dashboard:dev`; set the environment variable `VERSION` for another
   version and tag).

4. Run it with the config mounted and the variables passed through
   (`-e NAME` forwards the caller's environment):

   ```
   podman run -d --name home-dashboard -p 8080:8080 \
     -v ./config.yaml:/config.yaml:ro \
     -e DATABASE_URL -e MIKROTIK_PASSWORD \
     --read-only --cap-drop=ALL --security-opt=no-new-privileges:true \
     home-dashboard:dev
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
`MIKROTIK_USERNAME`, `MIKROTIK_PASSWORD`, optionally `SEARXNG_URL`, the
three `SNMP_*` variables and `GITHUB_TOKEN`);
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
| `mikrotik.poll_interval` | `10s` | Router poll cycle (duration string, greater than 0). |
| `electricity.url` | `https://api.spot-hinta.fi/TodayAndDayForward` | Spot-price endpoint. |
| `electricity.vat_percent` | `25.5` | VAT added to the no-tax price for display. |
| `electricity.margin_c_per_kwh` | `0` | Margin in c/kWh added for display. |
| `electricity.cheap_below` | `5.0` | Displayed price at or below this (c/kWh) is "cheap". Must be below `expensive_above`. |
| `electricity.expensive_above` | `15.0` | Displayed price at or above this (c/kWh) is "expensive". |
| `electricity.windows` | `["1h", "3h"]` | Durations of the cheapest-windows table. |
| `snmp.username` | empty (SNMP not configured) | SNMPv3 user, the same on every host, e.g. `"${SNMP_USERNAME}"`. See [host metrics](#host-metrics-over-snmp). |
| `snmp.auth_protocol` | `sha256` | `sha256` or `sha`; every host must use the same one. |
| `snmp.auth_passphrase` | empty | e.g. `"${SNMP_AUTH_PASSPHRASE}"`, at least 8 characters. |
| `snmp.priv_passphrase` | empty | e.g. `"${SNMP_PRIV_PASSPHRASE}"`, at least 8 characters. |
| `github.token` | empty (panel not configured) | `"${GITHUB_TOKEN}"`, a read-only token. See [GitHub pull requests](#github-pull-requests). |
| `github.accounts` | empty (panel not configured) | Up to 10 user or organization names, e.g. `["Sigurs", "SigursAgent"]`. |
| `github.api_url` | `https://api.github.com` | For the local test stack only. The token is sent to this address, so do not change it for real use. |
| `github.poll_interval` | `2m` | Time between updates, greater than 0. Below 2 minutes, many open pull requests can use up GitHub's hourly limit. |
| `checks` | — | Status-check targets (list, see below). |

Each `checks` entry:

| Key | Default | Meaning |
| --- | --- | --- |
| `name` | — (required) | Unique display name. |
| `type` | — (required) | `http`, `tcp` or `ssh`. |
| `target` | — (required) | URL (http), `host:port` (tcp) or `host:port` (ssh). |
| `group` | empty | Optional panel group heading. |
| `interval` | `30s` | Time between runs, greater than 0. |
| `timeout` | `5s` | Per-run timeout, greater than 0. |
| `expect_status` | `0` | http only: an extra status counted healthy on top of the 200–399 range. |
| `tls_skip_verify` | `false` | http only: skip certificate verification. |
| `private` | `false` | Blur the check's name until clicked (same reveal as the public IP and MACs) — for names that are sensitive on a shared screen. Status, latency and uptime stay visible. |
| `snmp_enabled` | `false` | Show the host's CPU, RAM and disk utilization. Needs `snmp_host`. |
| `snmp_host` | empty | Host or `host:port` (default port 161) the metrics are read from. |

When you add or edit a check in edit mode (✎), **Test** runs it once with the
values in the form and shows the state, latency and detail without saving
anything. A test ends after the check's timeout, at most 10 seconds. SNMP
metrics are not tested.

## Link icons

The server fetches the icon of every short link and bookmark, stores a copy in the
database and serves it itself, so the icons appear with the page. It uses the icon
URL of the link, or `/favicon.ico` of its site when that is empty. This happens at
startup and after a link is added, edited or imported, and then **once a day, also
when nobody opens the dashboard**. A failed fetch is tried again every hour.

The browser loads an icon directly from its site, as long as there is no copy. That
is always the case for:

- SVG icons and everything else that is not PNG, JPEG, GIF, WebP, BMP or ICO,
- icons over 256 KB, slower than 5 seconds or behind more than 3 redirects,
- sites whose certificate the server does not trust, such as self-signed ones,
- addresses with a user name or password in them,
- loopback and link-local addresses (`127.0.0.1`, `169.254.…`).

The log line `icon refresh` names the host and the reason of each failure.

## build.sh

| Command | What it does |
| --- | --- |
| `tidy` | `go mod tidy` — the only command that writes to the project, except that `visual` writes its output folder. |
| `lint` | `gofmt -l` and `go vet` in the pinned golang container. |
| `test` | `go test -race -count=1 ./...` via the compose test profile (starts the `db` service; the integration tests need it, everything else runs without a database). |
| `image` | builds the `dashboard`, `mockapi` and `snmpd` (test agent) images, tagged with the environment variable `VERSION` (`dev` without it); fails if one of the first two is 30 MB or larger. |
| `scan` | Trivy (pinned by digest, container only): `trivy fs` on the project with a read-only mount and the database cache in a named volume, then `podman save` + `trivy image --input` for each built image, and the browser image of `visual` if it exists — no container socket. Exits 1 on any CRITICAL/HIGH finding. |
| `up` | `compose up -d --build` (the local test stack). |
| `down` | `compose down`. |
| `logs` | follow the compose logs. |
| `smoke` | `up`, wait for `/healthz` (120 s budget), run the five PLAN.md §10 checks with curl against localhost, then `down` — even when a check fails. Each check prints PASS/FAIL. |
| `visual` | screenshots of the page at 390, 1000, 1279, 1280 and 1440 px (normal, edit mode, an open form, outdated sections) and a few layout checks, with mock data in a temporary stack. Works while another stack runs. The images go to `tools/visual/out/`. Each check prints PASS or FAIL; exits 1 on a FAIL. The first run builds a browser image of about 850 MB. |
| `all` | `lint test image scan smoke`, in order; stops at the first failure. |
| `deploy` | the owner's local deployment (`compose.deploy.yaml` — real router + SearXNG, no mockapi). Source `.env.local` first; warns if the MikroTik variables are unset. |
| `deploy-down` | stop the deployment stack. |

## The about page and licenses

`/about` shows the app version — injected at image build time from the
build argument `VERSION` via `-ldflags -X` — and the license list of every
module linked into the binary, plus the Go standard library and the vendored
SortableJS. Each entry expands its full license text with a plain `<details>`
element (no JavaScript).

A published image has a version like `2026.12.28-0a1b2c3-2`: the UTC date of
the commit, its short hash and the number of the build on that day, starting at
1. It is also the image's tag. Local builds show `dev`.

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

- `read` — read every setting (the dashboard reads interfaces, addresses,
  DHCP leases and the wifi registration table).
- `api` — use the API service.
- `rest-api` — use the REST endpoints under `/rest/...`, the only thing the
  dashboard calls.

The dashboard only ever sends GET requests to the configured `base_url`;
it cannot change anything on the router. Put the user and password in
`config.yaml` under `mikrotik:` (see `config.example.yaml`); with HTTPS and
a self-signed certificate, set `insecure_skip_verify: true` or point
`ca_file` at the router's certificate.

## Host metrics over SNMP

A status check can also show its host's utilization, for example
`CPU 12% · RAM 43% · Disk 81% /data`. The disk is the fullest one; hover to see
all of them. The metrics never change the check's status.

SNMP is **off for every check** until you switch it on: in edit mode (✎), open
the check, tick **SNMP metrics**, fill in the SNMP host and save. Unticking it
stops the polling and keeps the host. Setting the credentials polls nothing.

The dashboard only uses SNMPv3 with authentication and encryption. Create the
same user on every host you want metrics from:

- Choose two different long random passphrases of letters and digits, used for
  nothing else. The page has no login, so anyone on your network can point a
  check at their own machine and try to guess them offline.
- Use SHA-256 and AES (128 bit) everywhere. If a host offers no SHA-256, set
  `snmp.auth_protocol: "sha"` and use SHA (SHA-1) on **every** host.
- Allow UDP port 161 only from the machine that runs the dashboard.

Replace `AUTH-PASSPHRASE` and `PRIV-PASSPHRASE` below.

### Raspberry Pi OS, Debian, Ubuntu and Arch

1. Install the agent and stop it: `sudo apt install snmpd` or
   `sudo pacman -S net-snmp`, then `sudo systemctl stop snmpd`.
2. Add this line to `/var/lib/snmp/snmpd.conf` (Arch:
   `/var/net-snmp/snmpd.conf`; create it if it is missing). The agent replaces
   it with derived keys at the next start, which is why it must be stopped now:

   ```
   createUser dashboard SHA-256 "AUTH-PASSPHRASE" AES "PRIV-PASSPHRASE"
   ```

3. Replace `/etc/snmp/snmpd.conf` with the following. The Debian and Ubuntu
   default listens on localhost only and hides these values:

   ```
   agentaddress udp:161
   view dashboard included .1.3.6.1.2.1.25.2
   view dashboard included .1.3.6.1.2.1.25.3.3
   view dashboard included .1.3.6.1.4.1.2021.4
   rouser dashboard authpriv -V dashboard
   ```

4. Start it: `sudo systemctl enable --now snmpd`.

### Unraid

> Based on the plugin's source code; not tested on an Unraid server.

1. Install the community **SNMP** plugin (Unraid 7 or newer).
2. In Settings → User Utilities → SNMP, change the line `rocommunity public` to
   the first line below and add the others. Keep that first line: the plugin
   tests itself with it at every boot, and it only answers the server itself.

   ```
   rocommunity public 127.0.0.1
   createUser dashboard SHA-256 "AUTH-PASSPHRASE" AES "PRIV-PASSPHRASE"
   view dashboard included .1.3.6.1.2.1.25.2
   view dashboard included .1.3.6.1.2.1.25.3.3
   view dashboard included .1.3.6.1.4.1.2021.4
   rouser dashboard authpriv -V dashboard
   ```

The plugin saves this text to the flash drive and restores it at boot, so the
passphrases are readable there and on the settings page. The array disks, pools
and `/boot` are listed separately; `/mnt/user` is not available. An array disk
that Unraid fills on purpose is therefore the one shown. `ignoreMount /mnt/disk1`
in the same text leaves a disk out.

### MikroTik

> From the RouterOS 7.26 manual; not tested on a router.

RouterOS calls the user a community. Replace the address with the dashboard's:

```
/snmp/community/add name=dashboard security=private addresses=192.168.88.10/32 \
  authentication-protocol=SHA256 authentication-password=AUTH-PASSPHRASE \
  encryption-protocol=AES encryption-password=PRIV-PASSPHRASE
/snmp/community/set [find name=public] read-access=no
/snmp/set enabled=yes
```

Older versions may offer only MD5 and SHA1; see the note on SHA above.

### When the line says "Metrics unavailable"

Hover over it for the reason. "Not authentic" means a wrong user name,
authentication passphrase or protocol. "Request timeout" or "deadline exceeded"
can mean:

- the agent is not running, or listens on localhost only
- a firewall drops UDP 161, or (MikroTik) `addresses` does not include the
  dashboard
- the encryption passphrase differs, which agents answer with silence

A "—" instead of CPU shortly after the agent starts is normal: it needs about a
minute of history. Leave net-snmp's `realStorageUnits` option off, because it
gives wrong sizes for large disks. The percentages count space reserved for
root as free, so they can be a little lower than `df` shows.

## GitHub pull requests

The panel lists the open pull requests in the repositories of the accounts in
`github.accounts`, plus those the accounts opened elsewhere. Those that are ready
to merge come first. It is read-only: each entry links to GitHub, where you merge.

### Create the token

1. Log in to GitHub as the owner of the repositories (`Sigurs`) and open this
   link, which fills in the form for a fine-grained token:

   <https://github.com/settings/personal-access-tokens/new?name=home-dashboard&target_name=Sigurs&expires_in=90&pull_requests=read&actions=read&statuses=read>

2. Before you generate it, check the form:
   - **Resource owner:** `Sigurs`
   - **Repository access:** All repositories
   - **Permissions:** Pull requests, Actions and Commit statuses, each
     **Read-only**. GitHub adds Metadata itself. Nothing else is needed.
3. Put it into `.env.local` as `GITHUB_TOKEN=…` and start the dashboard again.

When the token expires, the panel says "GitHub rejected the token". Open the token
in GitHub's settings, choose **Regenerate token**, replace the value in
`.env.local` and start the dashboard again.

### What the status means

Each entry starts with an icon; hover over it for the status and the reason.

| Status | Meaning |
| --- | --- |
| ready (tick) | GitHub allows the merge and all checks passed, or there are none; the hover text says which. |
| blocked (triangle) | A rule of the repository prevents the merge, such as a missing review or an outdated branch. |
| checks failing (cross) | At least one check failed. |
| checks running (clock) | At least one check has not finished. |
| conflicts (two arrowheads) | It conflicts with the target branch. |
| changes requested (speech bubble) | A reviewer asked for changes. |
| status unknown (hollow square) | The dashboard cannot confirm that it is ready. |
| draft (dashed square) | The author marked it as a draft. |

### Good to know

- **Refresh now:** the round arrow after the title asks GitHub at once, for example
  after a merge. It is dimmed until the answer is there. Within 10 seconds of the
  last update it asks nothing and shows that result, to save GitHub's hourly limit.
- **Private repositories:** their name and title are blurred until you click them.
  This only guards against glances: the page has no login, so everyone who can open
  it can also read them in its source.
- **What the token cannot see:** it covers the private repositories of one owner.
  Private repositories of the other accounts are missing from the list, without a
  note. Public ones are always included.
- **Checks by other apps** than GitHub Actions cannot be read directly. If such a
  check has not passed, the pull request is shown as "status unknown".
- At most 50 pull requests are shown; the panel says when there are more.
