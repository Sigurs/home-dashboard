# Home dashboard: implementation plan

This plan is for an autonomous coding agent working without supervision. Follow it phase by phase. Each phase ends with a **Check**. Don't start the next phase until that check passes.

## 0. Ground rules for the agent

- **Containers only.** Run every Go, Postgres and Trivy command in a container through `./build.sh`. Never install anything on the host. The host has **podman** 5.7 (no docker) and **podman-compose** 1.5, which the owner installed and confirmed working on 2026-12-13. Make sure `compose.yaml` and `build.sh` work with podman-compose.
- **Dependencies.** Use only the dependencies in §3. If you think you need another one, don't add it. Write it under "Proposed" in `NOTES.md` and work around it.
- **Decisions.** When this plan leaves something open, pick the simplest option that satisfies it. Record the decision in `NOTES.md` under "Decisions" and keep going. Don't stop to ask.
- **Stuck.** If the same error comes back three times, or a phase can't pass its check, record what you tried in `NOTES.md` under "Blocked". Then move on to the next phase that doesn't depend on it.
- **Secrets.** Never read `.env*`, keys or credential files. Commit `.env.example` only. The compose setup for local testing uses dummy credentials written inline in `compose.yaml`, which is fine because they protect nothing.
- **Times of day.** Keep times of day and timestamps out of committed files and commit messages. This includes fixtures: write fixture dates as dates or as offsets relative to the fixture's start. Dates are fine.
- **Git.** The repository already exists, on branch **`master`**. Use it; don't run `git init` and don't rename the branch. **The owner asked for one commit per phase:** commit only after the phase's check passes and its OpenSpec change is archived. Each commit includes that phase's `openspec/` changes. Use messages like `phase 3: status checks`. **Don't add a `Co-Authored-By` line or any other attribution trailer** (the owner's request).
  If a phase ends up blocked, commit what works, start the message with `phase N (incomplete): …`, and record the details in `NOTES.md`. **Never push, and never add a remote.**
- **OpenSpec workflow (the owner's request).** OpenSpec is already set up for Claude Code and opencode: `openspec/`, `.agents/skills/` and `.claude/skills/`. Don't run `openspec init` again. Every phase in §11 is one OpenSpec change, and goes through three skills in order:
  1. `openspec-propose`: turn the phase's row in §11, plus the parts of §5–§10 it touches, into a proposal, specs, a design and a task list. This PLAN is the source of truth. Put the phase's Check into the tasks as the acceptance criteria.
  2. `openspec-apply-change`: implement the tasks and tick them off.
  3. `openspec-archive-change`: archive the change, merging its delta specs into `openspec/specs/`.

  The owner gives these standing answers for the whole run:
  - Once a proposal is complete, go straight on to apply it. This plan is the request to build, so don't wait for a new message.
  - Once its tasks and the phase check pass, archive it.
  - Where a skill would stop to ask a question, take the default in this plan, record the decision in `NOTES.md`, and continue.
  - Never archive a change that has unfinished tasks. Leave it active and treat the phase as blocked.
- **Subagents.** You are the orchestrator. Keep your own context small, because the run is long.
  - **One subagent per phase.** Give a fresh general-purpose subagent the propose → apply steps for one phase. Tell it to read `PLAN.md`, `NOTES.md` and `openspec/specs/` itself, and to report back briefly: what it built, the test results, and any decisions or blockers.
  - **Check it yourself.** When a subagent finishes, run the phase check yourself, then archive and commit.
  - **Review with a separate subagent.** Before archiving, have a separate read-only subagent check the phase's diff against its specs and §0. Fix anything real that it finds.
  - **No parallel builds.** Don't run two phases' subagents at the same time; they share files. Read-only research can run in parallel, for example checking the MikroTik REST field names in phase 6.
  - **Subagents follow §0 too.** Subagents never commit. You do.
- **Code style.** Write plain, idiomatic Go and favour the standard library. The owner mainly writes Python, so add a short comment wherever a Go idiom won't be obvious (goroutines with `context`, `go:embed`, struct tags). Don't add abstractions with only one use.
- **End of run.** Finish with `NOTES.md`. It should cover what was done, the decisions you made, deviations from this plan, anything blocked or proposed, and what the owner must check by hand (for example the visual look, or the real router).

## 1. Product summary

This is an unauthenticated start page for a home LAN, served by one Go binary with Postgres behind it. It has these panels:

| Panel | Source | Editable in the UI |
|---|---|---|
| Short links (top bar: argocd, notes, chat, …) | Postgres | yes |
| Bookmarks: groups of links, add/edit/delete, drag to reorder | Postgres | yes |
| Status checks: HTTP, TCP, SSH | `config.yaml`, results in Postgres | no (see §6) |
| Electricity price, Finland | spot-hinta.fi, cached in Postgres | no |
| Internet: live WAN rx/tx and a 24h graph, public IP | MikroTik REST API | no |
| Wifi clients: name, band, signal, rate, uptime | MikroTik REST API | no |
| Router health: model, RouterOS version, uptime, CPU, memory, temperature | MikroTik REST API | no |
| New devices: DHCP leases not seen before, with an "acknowledge" button | MikroTik and Postgres | acknowledge only |
| Search box: `/` focuses it, typing filters bookmarks and short links, Enter opens the first match or else a web search | client-side | n/a |
| About page: app version and third-party licenses | generated at build time | n/a |
| Export/import of bookmarks and short links as JSON | Postgres | yes |

The colour theme is **Tokyo Night** (§8).

Out of scope for this run: login, Wake-on-LAN, notifications, per-client traffic, ping (ICMP) checks. Record ideas for these in `NOTES.md`.

## 2. Assumptions (defaults the owner didn't override)

- **Network.** The dashboard is reachable on the LAN only, and anyone on the LAN may edit bookmarks and short links. Cross-site requests that try to change data are blocked (§6).
- **Router.** The MikroTik runs RouterOS 7, with REST over HTTPS and a read-only API user. Where the wifi client list comes from is configurable (`wifi` / `wireless` / `capsman`), because the router model is unknown.
- **History.** Check results and WAN samples are kept for 7 days. Electricity prices are kept for 90 days.
- **Timezone.** Display uses `Europe/Helsinki`. Postgres stores `timestamptz` (UTC).
- **Testing.** Local testing never touches the real router or the real price API. A mock service (`cmd/mockapi`) serves fixtures for both.

## 3. Approved stack and dependencies

**The owner approved every dependency and image in this table on 2026-12-13, at these versions.** Don't upgrade, downgrade or swap any of them. The one exception: pin the distroless image to the digest you get when you first pull it, and record that digest in `NOTES.md`.

| What | Version | Notes |
|---|---|---|
| Go | 1.27.x | `golang:1.27-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c`, used for the build/test container (it includes gcc, so `-race` works) |
| Runtime image | `gcr.io/distroless/static-debian13:nonroot` | Pin it by digest when first pulled. Static binary built with `CGO_ENABLED=0`. Target final image size is under 30 MB |
| Postgres | `postgres:18-alpine@sha256:160c9d77c84f677c94b26bd4756374f9e5a482a2d225b727776e4d8ad864bf58` | |
| Trivy | `aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36` | |
| `github.com/jackc/pgx/v5` | v5.13.0 | Postgres driver and pool (`pgxpool`) |
| `go.yaml.in/yaml/v4` | v4.0.0 | Reads `config.yaml` |
| `github.com/gosnmp/gosnmp` | v1.47.0 | SNMPv3 client for the host metrics, approved 2026-12-22. v1.47.0 or newer: older versions have GHSA-w96x-5v55-24xx (critical), which Trivy may not report |
| SNMP test agent base | `alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e` | Test only (the `snmpd` image), approved 2026-12-22 |
| SortableJS | 1.15.7 | Vendored into `web/static/vendor/sortable/` with its LICENSE. Drag-and-drop with touch support |

All image digests, including the distroless pin (`sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`), are multi-arch OCI index digests of the same approved versions: their `linux/amd64` entries are the amd64 manifests pinned before, and they also resolve on arm64.

The standard library covers everything else:
- `net/http` ServeMux route patterns, and `http.CrossOriginProtection` for blocking cross-site writes
- `html/template` for pages
- `log/slog` for logs
- `embed` for templates, static files and migrations
- `time/tzdata` for timezone data

There is no HTMX and no JS framework: live panels use a small vanilla `app.js` (§7). There's no migration library either; a roughly 40-line runner applies embedded SQL files (§5).

## 4. Repository layout

```
cmd/dashboard/        main.go: flags, wiring; subcommand `healthcheck` (distroless has no curl)
cmd/mockapi/          fake MikroTik REST and fake spot-hinta API, serving embedded fixtures
internal/config/      load YAML, expand ${ENV} with os.ExpandEnv, validate, defaults
internal/store/       pgxpool, embedded migrations, queries
internal/links/       short links and bookmarks: handlers and logic
internal/checks/      HTTP/TCP/SSH checkers and scheduler
internal/electricity/ fetch, store, classify, cheapest-window
internal/mikrotik/    REST client, poller, traffic rate, leases/new devices
internal/web/         server, middleware, templates and render helpers, SVG charts
internal/about/       version (ldflags) and licenses.json (generated, gitignored)
tools/genlicenses/    writes internal/about/licenses.json
migrations/           001_init.sql, …
web/templates/  web/static/ (app.css, app.js, vendor/)
Dockerfile  compose.yaml  build.sh  VERSION  config.example.yaml  .env.example
.gitignore  .dockerignore  README.md  NOTES.md
```

## 5. Data model (`migrations/001_init.sql`)

```
schema_migrations(version int primary key)
shortlinks(id bigserial pk, title text not null, url text not null, icon_url text, position int not null)
bookmark_groups(id bigserial pk, name text not null, position int not null)
bookmarks(id bigserial pk, group_id bigint not null references bookmark_groups on delete cascade,
          title text not null, url text not null, description text, icon_url text, position int not null)
check_results(check_name text, checked_at timestamptz, ok bool, latency_ms int, detail text,
              cert_expires_at timestamptz, primary key (check_name, checked_at))
wan_samples(sampled_at timestamptz pk, rx_bps bigint, tx_bps bigint)          -- 1 row per minute
electricity_prices(starts_at timestamptz pk, price_eur_mwh_novat numeric not null) -- 15-min slots
devices(mac text pk, hostname text, first_seen timestamptz, last_seen timestamptz, acknowledged bool default false)
```

How migrations work:
- Migration files are embedded with `go:embed`.
- On startup, each file whose number is higher than the stored version is applied in its own transaction.
- A retention job runs hourly and deletes rows older than the limits in §2.

## 6. Behaviour by feature

### Short links and bookmarks
- **Validation.** URLs must be `http` or `https`. Titles must be 1–100 characters.
- **Editing.**
  - Edit mode is a toggle (a pencil icon). When it's on, the page shows add/edit/delete controls and drag handles.
  - Forms are plain HTML forms using POST, then a redirect.
  - Deleting asks for confirmation first.
- **Reorder.** `POST /api/{shortlinks|groups|bookmarks}/order` takes `{ids:[…]}`. For bookmarks it also takes `group_id`, so a bookmark can be moved between groups. One transaction rewrites `position`.
- **Icons.** If `icon_url` is empty, use `<origin>/favicon.ico` of the link. If the image fails to load, show a coloured first-letter badge. Handle the failure with a capture-phase `error` listener in `app.js`, because inline `onerror` handlers are blocked by the CSP.
- **Export.** `GET /api/export` returns `{shortlinks, groups:[{name, bookmarks:[…]}]}`.
- **Import.** `POST /api/import` takes the same JSON and **replaces** everything in one transaction. The UI confirms before importing.
- **First run.** When the tables are empty, seed them with example short links (ArgoCD, Notes, Chat) and one example group, so the page isn't blank.
- **Cross-site protection.** Wrap every route that changes data in `http.CrossOriginProtection`. Add a test showing that a cross-origin POST gets 403.

### Status checks (config only)
Because nobody has to log in, letting anyone on the LAN add check targets would turn the server into a port scanner. So checks are defined in `config.yaml` only.

The check types:
- **http:** a GET request.
  - Healthy means status 200–399, or a configured `expect_status`.
  - Records latency.
  - For HTTPS, also records when the certificate expires.
  - Supports a per-check `tls_skip_verify`.
  - Doesn't follow redirects to other hosts.
- **tcp:** opens a connection and closes it.
- **ssh:** opens a TCP connection and reads one line. Healthy means the line starts with `SSH-`. It never authenticates.

Scheduling and display:
- **Timing.** The default interval is 30 s and the default timeout 5 s, both configurable per check. Each check runs in its own goroutine, and all of them stop when the shared `context` is cancelled.
- **Status dots:**
  - green: up
  - red: down; hovering shows the error
  - yellow: the certificate expires in under 14 days, or latency is over the slow threshold (default 1000 ms)
- **Per check:** the panel also shows the last latency, uptime % over 24 h, and a latency sparkline.
- **Groups.** Checks can be grouped by an optional `group` field.

### Electricity (Finland)
- **Source.** `GET https://api.spot-hinta.fi/TodayAndDayForward`. I verified the response on 2026-12-13:
  - It's a JSON array of `{"Rank":4,"DateTime":"2026-12-13T00:00:00+02:00","PriceNoTax":0.05427,"PriceWithTax":0.06811}`.
  - Prices are in **EUR/kWh**, in **15-minute** slots.
  - `PriceWithTax` includes 25.5 % VAT.
- **Storage.** Store `PriceNoTax`, converted to EUR/MWh. Compute VAT ourselves (`vat_percent`, default 25.5) and add an optional `margin_c_per_kwh` (the supplier's margin, default 0).
- **Display.** Show c/kWh including VAT and margin, with three decimals in tooltips and two in the main display.
- **Fetching.**
  - Fetch on startup, then every 30 minutes.
  - Use upsert, so fetching twice is harmless.
  - Send `User-Agent: home-dashboard`.
  - Tomorrow's prices appear early in the afternoon, Finnish time, so the 30-minute schedule picks them up.
  - If a fetch fails, keep showing cached data and mark the panel "stale" when the latest slot ends within 2 hours.
- **Classification.** Use thresholds on the price as displayed:
  - `cheap_below` (default 5.0 c/kWh): green
  - `expensive_above` (default 15.0): red
  - in between: yellow
  - negative prices: cyan
  - Always show a text label next to the colour, for colour-blind readers.
- **Panel contents:**
  - the current price, big and coloured, with its label
  - today's average, minimum and maximum
  - an SVG bar chart of today and tomorrow (one bar per 15-minute slot), with a marker for now and a line at midnight
  - the **cheapest window** within the next 24 h for each duration in `windows` (default `[1h, 3h]`), showing start, end and average price
- **Tests:**
  - parsing the fixture
  - VAT and margin maths
  - classification boundaries
  - cheapest window
  - **daylight-saving days:** 92 and 100 slots. Generate these fixtures from code, not as literal files with times in them.

### MikroTik
- **Connection.**
  - REST with Basic auth to `base_url` (for example `https://192.168.88.1`).
  - The certificate is either checked against `ca_file`, or skipped with `insecure_skip_verify` (default false).
  - Client timeout is 5 s.
  - The poll interval is 10 s by default.
  - Read-only GET requests only.
- **Endpoints.** These field names are the agent's best knowledge. Check them against help.mikrotik.com (REST API, `/interface`, `/interface/wifi/registration-table`) before writing the fixtures:
  - `/rest/system/resource`: `board-name`, `version`, `uptime`, `cpu-load`, `free-memory`, `total-memory`
  - `/rest/system/health`: a list of `{name, value, type}`; show temperature if present
  - `/rest/interface?name=<wan_interface>`: `rx-byte`, `tx-byte`
  - `/rest/ip/address?interface=<wan_interface>`: public IP
  - registration table, depending on `wifi_source`:
    - `wifi`: `/rest/interface/wifi/registration-table`
    - `wireless`: `/rest/interface/wireless/registration-table`
    - `capsman`: `/rest/caps-man/registration-table`
  - `/rest/ip/dhcp-server/lease`: `mac-address`, `host-name`, `comment`, `address`
- **Traffic rate.**
  - Compute it from the change in byte counters divided by elapsed time.
  - When a counter goes down (reset or reboot), skip that sample.
  - Keep the latest value in memory for the live display.
  - Write one 1-minute average per minute to `wan_samples`.
  - Show Mbit/s, plus a 24 h SVG area chart of rx and tx.
- **Wifi clients.** Match registration entries to DHCP leases by MAC address. The display name is the lease `comment`, otherwise `host-name`, otherwise the MAC address. Sort by name. Show a count in the summary tile.
- **New devices.** On each poll, upsert every lease MAC into `devices`. A device counts as "new" if it's unacknowledged and was first seen within the last 7 days. `POST /api/devices/{mac}/ack` acknowledges it.
- **Router unreachable.** The panels show "router unreachable" with the last error, and the rest of the page keeps working.
- **README.** Document how to create the read-only user, and mark these commands as to be checked against the docs:
  `/user group add name=dashboard policy=read,api,rest-api` and `/user add name=dashboard group=dashboard password=…`

### About page
- **Location.** `/about`, linked from an ⓘ icon at the right end of the top bar.
- **Version.** Read from the `VERSION` file at build time and injected with `-ldflags "-X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)"`. Start at `0.1.0`.
- **Licenses.** `tools/genlicenses` runs `go list -deps -f '{{with .Module}}…{{end}}' ./cmd/dashboard`. For each module, it finds the LICENSE file in the module directory and records the module path, version, license name (from the first lines of the file) and full text. It also adds the Go standard library and everything under `web/static/vendor/*/LICENSE`, then writes `internal/about/licenses.json`.
- **Generation.** `go generate ./...` runs the tool. Both the Dockerfile and the test command run it before compiling.
- **Display.** The page lists each license; clicking one expands its full text.

### Cross-cutting
- **Config.** `config.yaml` is mounted read-only. Secrets come only from environment variables, expanded into the config with `${VAR}`: `DATABASE_URL` and `MIKROTIK_PASSWORD`.
- **Health.** `/healthz` returns 200 when the database ping succeeds. The Compose healthcheck runs `["/dashboard","healthcheck"]`.
- **Logging.** Use `slog` with JSON output: one log line per request (method, path, status, duration) and one per poll cycle for each source (ok, latency, item count, error).
- **Security headers:**
  - `Content-Security-Policy: default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'`
  - `X-Content-Type-Options: nosniff`
  - `Referrer-Policy: no-referrer`
- **Shutdown.** On SIGTERM, cancel the context, wait for the pollers to stop, and close the database pool.

## 7. Page layout

```
┌──────────────────────────────────────────────────────────────────────────┐
│ [argocd] [notes] [chat] [+]        [ / search…            ]    ✎   ⓘ     │ short links, search, edit mode, about
├───────────────┬───────────────┬────────────────┬─────────────────────────┤
│ ⚡ 4.21 c/kWh │ ↓ 84 Mbit/s   │ ● 11/12 up     │ 📶 17 wifi clients      │ summary tiles (refresh 10 s)
│   cheap       │ ↑ 6 Mbit/s    │   nas-ssh down │   2 new devices         │
├───────────────┴───────────────┴────────────────┴─────────────────────────┤
│ Bookmarks: groups as columns (drag bookmarks and groups; responsive grid)│
├──────────────────────────────────────┬───────────────────────────────────┤
│ Electricity today+tomorrow (SVG bars)│ Status checks (dot, name, latency,│
│ cheapest 1h: 03:00–04:00 2.1 c       │ 24h uptime %, sparkline)          │
├──────────────────────────────────────┼───────────────────────────────────┤
│ Internet 24h (SVG area)              │ Router health                     │
├──────────────────────────────────────┴───────────────────────────────────┤
│ Wifi clients table / New devices (collapsible <details>)                 │
└──────────────────────────────────────────────────────────────────────────┘
```

- **Live refresh.** Each live panel is rendered on the server and also served as a fragment at `/fragment/<name>`. An element with `data-refresh="10"` is replaced with a fresh fetch every N seconds. `app.js` should stay under about 150 lines and include the search and edit-mode toggle.
- **No JavaScript.** Without JS, everything except drag-and-drop still works.
- **Layout.** Use CSS grid. The grid collapses to one column under 800 px wide.

## 8. Tokyo Night theme (`web/static/night-city/`)

Changed by the owner (openspec change `ui-refresh`): the look is now the reusable
`night-city` theme, described in `web/static/night-city/DESIGN.md`. `app.css` holds only
the dashboard's own layout and parts. The palette is the same, with the prefix `--nc-`:

```
--nc-bg:#1a1b26; --nc-bg-dark:#16161e; --nc-bg-hl:#292e42; --nc-border:#414868;
--nc-fg:#c0caf5; --nc-fg-dim:#a9b1d6; --nc-comment:#565f89;
--nc-blue:#7aa2f7; --nc-cyan:#7dcfff; --nc-green:#9ece6a; --nc-yellow:#e0af68;
--nc-orange:#ff9e64; --nc-red:#f7768e; --nc-magenta:#bb9af7; --nc-teal:#73daca;
```

- **Surfaces.** A pixel-art street at night is behind the page. Panels are flat, 92% opaque, with a 1 px `--nc-border` line, square corners and the title set into the line.
- **Text and links.** Links have the text colour, panel titles are `--nc-blue`, muted text is `--nc-muted`.
- **Font.** Use the system font stack, with a monospace font for numbers.
- **Charts.** rx as an area in `--nc-cyan`, tx as a line in `--nc-magenta`, price bars in the classification colours.

## 9. Config example (`config.example.yaml`)

```yaml
listen: ":8080"
database_url: "${DATABASE_URL}"
timezone: "Europe/Helsinki"
mikrotik:
  base_url: "https://192.168.88.1"
  user: "dashboard"
  password: "${MIKROTIK_PASSWORD}"
  insecure_skip_verify: false
  ca_file: ""
  wan_interface: "ether1"
  wifi_source: "wifi"        # wifi | wireless | capsman
  poll_interval: "10s"
electricity:
  url: "https://api.spot-hinta.fi/TodayAndDayForward"
  vat_percent: 25.5
  margin_c_per_kwh: 0
  cheap_below: 5.0
  expensive_above: 15.0
  windows: ["1h", "3h"]
checks:
  - {name: "NAS web", type: http, target: "https://nas.lan", group: "servers"}
  - {name: "NAS ssh", type: ssh,  target: "nas.lan:22",      group: "servers"}
  - {name: "Router",  type: tcp,  target: "192.168.88.1:443", interval: "60s"}
```

Startup validation must fail with a clear message on: an unknown check type, a duplicate check name, a bad duration, or `cheap_below >= expensive_above`. Every key except `database_url` has a default.

## 10. Build and local testing

### `Dockerfile` (multi-stage)
1. `build` stage (golang pinned image):
   - `go mod download`
   - `go generate ./...`
   - `go build -trimpath -ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)"`, with `CGO_ENABLED=0`, for `./cmd/dashboard` and `./cmd/mockapi`
2. `dashboard` stage: distroless static nonroot, `COPY --from=build /out/dashboard /dashboard`, `USER 65532`, `ENTRYPOINT ["/dashboard"]`
3. `mockapi` stage: the same, with the mockapi binary

### `compose.yaml` (local testing)
- **`db`:** postgres pinned.
  - `POSTGRES_PASSWORD=dashboard` (a dummy, for local use only).
  - Healthcheck: `pg_isready`.
  - Data in a named volume.
- **`mockapi`:** serves the MikroTik fixtures under `/rest/...` and the price fixture at `/TodayAndDayForward`.
  - Prices are generated around "today" in Europe/Helsinki.
  - Byte counters go up over time so the rates move.
- **`dashboard`:**
  - Built from the Dockerfile.
  - Mounts `./config.compose.yaml:/config.yaml:ro`, which points at `http://mockapi:8081` for both sources.
  - Port `8080:8080`.
  - Waits for `db` to be healthy.
  - Settings: `read_only: true`, `user: "65532"`, `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`.
- **`test`** (profile `test`):
  - golang pinned image.
  - Project mounted **read-only** at `/src`.
  - `GOCACHE` and `GOMODCACHE` in named volumes, with podman's `:U` option so a non-root user can write to them. `GOFLAGS=-buildvcs=false`.
  - `DATABASE_URL` points at `db`.
  - Runs `go generate` and the tests. `go generate` writes `licenses.json` into the source tree, so the test service copies `/src` to a writable `/tmp/src` and runs there.
- **Hardening.** No service gets the Docker socket, SSH agent or host credentials.

### `build.sh` (bash, `set -euo pipefail`)
`CONTAINER=${CONTAINER:-podman}`. Subcommands:

| Command | Does |
|---|---|
| `tidy` | `go mod tidy` in the golang container, with the project mounted **read-write**. The only command that writes to the project. |
| `lint` | `gofmt -l` (fails if any file is listed) and `go vet ./...` |
| `test` | `compose --profile test run --rm test`, which runs `go test -race -count=1 ./...` with the database available |
| `image` | builds the `dashboard` and `mockapi` targets, tagged `home-dashboard:$(cat VERSION)` and `home-dashboard-mockapi:…`, and prints the image sizes |
| `scan` | `trivy fs` on the project (read-only mount). Then, for each image, `podman save` it to the scratch directory and run `trivy image --input`, with no socket. Exit code 1 on CRITICAL/HIGH. Trivy's database cache goes in a named volume. |
| `up` / `down` / `logs` | compose up -d --build / down / logs -f |
| `smoke` | `up`, wait for `/healthz`, then run the smoke checks below with curl, then `down` |
| `all` | `lint test image scan smoke` |

Use time limits: `timeout 600` around test and scan, and `timeout 120` for waiting on health.

The `smoke` checks:
1. `/` returns 200 and contains the seeded short link titles.
2. The fragment endpoints return 200, and the electricity fragment contains `c/kWh`.
3. A same-origin `POST` adds a bookmark, and a cross-origin `POST` with `Origin: http://evil.example` returns 403.
4. `/api/export` is valid JSON that includes the new bookmark.
5. `/about` lists `github.com/jackc/pgx/v5`.

## 11. Phases

Each row is one OpenSpec change (§0), named `phase-NN-<slug>`: `phase-01-scaffold`, `phase-02-config-store`, `phase-03-links`, `phase-04-checks`, `phase-05-electricity`, `phase-06-mikrotik`, `phase-07-charts`, `phase-08-about`, `phase-09-hardening`.

| # | Phase | Check |
|---|---|---|
| 1 | Write the scaffold: `go.mod` (module `github.com/sigurs/home-dashboard`), `VERSION`, Dockerfile, compose, `build.sh`, `.gitignore` (`.env`, `internal/about/licenses.json`), `/healthz`, an empty page with the theme | `./build.sh lint test image` pass. Image under 30 MB. `./build.sh up` then `curl localhost:8080/healthz` returns 200 |
| 2 | Config loading and validation. Store, migrations, retention job | Table tests for config. The integration test migrates a fresh DB, then migrates again with no change |
| 3 | Short links, bookmarks, edit mode, reorder, export/import, search, first-run seeding | `httptest` tests: CRUD, reorder across groups, rejected `javascript:` URL, cross-origin 403, export→import round trip |
| 4 | Status checks and panel | Tests against an `httptest` server (200, 500, slow), an expiring TLS certificate from `httptest.NewTLSServer`, a TCP listener, a fake SSH banner listener, a closed port |
| 5 | Electricity: fetcher, store, panel and chart | Tests from §6, including the DST days |
| 6 | MikroTik client, poller, mockapi, the four panels, new devices | Tests against mockapi fixtures: rate maths with a counter reset, lease join, new/acknowledge flow, unreachable router |
| 7 | 24h charts (WAN, latency sparklines), summary tiles, fragment refresh | Tests that the chart SVG is well formed and handles empty data |
| 8 | About page and license generation. README covering setup, the MikroTik user, the config reference, `build.sh` usage | `/about` lists every module in `go list -m all` that ends up in the binary, plus SortableJS |
| 9 | Hardening and wrap-up | `./build.sh all` passes. Trivy finds no CRITICAL/HIGH issues; if it finds any, record CVE, package, installed and fixed versions in `NOTES.md` and don't use `.trivyignore` without a reason. `NOTES.md` written |
