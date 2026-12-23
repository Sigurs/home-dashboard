# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- `faviconURL` in `internal/links/links.go` gives the stored `icon_url`, or `<origin>/favicon.ico`.
  `index.html` uses it in two `<img loading="lazy">` tags.
- The badge listener in `app.js` misses errors from before the script ran, and nothing checks for
  them later. `app.js` has exactly 450 lines, which is also its limit in `TestAppJSSizeBudget`.
- The dashboard has no login. Anybody who can open it can enter links, and those rightly point to
  private addresses. Status checks already make the server connect to targets entered on the page.

## Goals / Non-Goals

**Goals:** icons appear with the page on repeat visits; nothing that works today stops working.

**Non-Goals:** caching every icon. What cannot be cached safely or simply keeps its direct address.

## Decisions

### 1. Store icons in Postgres and serve them by content hash

```sql
CREATE TABLE link_icons (
	source_url   text PRIMARY KEY,       -- address the icon was fetched from
	hash         text NOT NULL,          -- SHA-256 of data, hex
	content_type text NOT NULL,
	data         bytea NOT NULL,
	fetched_at   timestamptz NOT NULL    -- last successful fetch
);
```

The table holds only successes. It is keyed by address, so links that share an icon share a row, and
an import that replaces all links keeps their icons.

`GET /icons/{hash}` answers with the stored type and
`Cache-Control: public, max-age=31536000, immutable`, or 404 for an unknown hash. It takes no
address. New content gets a new hash, and so a new URL.

`pageData` reads the address-to-hash map with one query. If that query fails, it is logged and the
page uses the direct addresses.

Alternatives:
- *Only fix the missed errors (Decision 5)*: smallest change. It cures the blanks, not the delay.
- *A public favicon service*: tells a third party which hosts are linked, and cannot see LAN hosts.
- *Fetch when the browser asks*: the first load stays slow, and a route that fetches addresses from
  the request is an open proxy.
- *Files on disk*: the container is read-only and has no volume.

### 2. One loop that compares and fetches

`internal/icons` runs one goroutine on the shutdown context. A cycle runs at startup, every hour,
and when `internal/links` signals a created, edited or imported link (a channel with capacity 1, as
for `checks`). Each cycle:

1. lists the icon addresses of all links; if that fails, the cycle ends here,
2. deletes rows whose address is not in the list,
3. fetches, one after the other, every address without a row or with a row older than 24 hours.

A failure writes nothing. The old icon therefore stays, and the next cycle tries again, so the
hourly cycle is the retry spacing and no failure state is needed.

Fetching in sequence can take minutes when many sites hang (5 s each). Meanwhile the page uses the
direct addresses, so parallel fetching is not worth its code.

### 3. Limits of a fetch

| Limit | Value |
| --- | --- |
| Address, also of each redirect | `http` or `https`, no user name or password in it |
| Redirects | 3 |
| Time, including redirects and body | 5 s |
| Size, after decompression | 256 KB |
| Status | 200 |
| Type | PNG, JPEG, GIF, WebP, BMP or ICO, recognised from the content |
| Refused target addresses | loopback, link-local, unspecified, multicast |

- The type comes from `http.DetectContentType`; the site's own header is ignored. The server never
  decodes the image.
- Target addresses are checked in `net.Dialer.Control`, a hook that runs after name resolution and
  before connecting. It therefore covers redirects and names whose address changes. IPv4 addresses
  written as IPv6 are converted first. Link-local covers the usual cloud metadata address
  169.254.169.254. Inside the container, loopback is the dashboard itself, never what the user means.
- Private ranges stay allowed, because that is where most links point.
- The client has its own transport without a proxy, since a proxy would bypass the address check.
  It has no cookie jar. Go adds a `Referer` header to redirected requests, which would pass a secret
  in the icon address to another host, so the redirect check removes it.
- Certificates are verified. A site with a private CA keeps its direct address.

Tests need loopback for `httptest`, so the address check is a field that tests replace.

### 4. SVG icons are not cached

An SVG can contain scripts, which would run with the dashboard's rights if somebody opened the icon
directly. SVG icons therefore keep their direct address and load as today. `DetectContentType` does
not recognise SVG, so this needs no code.

Alternative: serve them with their own policy
(`default-src 'none'; style-src 'unsafe-inline'; sandbox`). The handler could override the global
header, but it would also need its own SVG detection, and the page's safety would depend on that one
header. It can be added later if many icons are SVG.

### 5. Load failed icons again once the script runs

After the listener is registered, `app.js` sets `img.src = img.src` on every icon with
`complete && naturalWidth === 0`. This starts the load again, and a second failure reaches the
listener.

Replacing the icon at once would save that request, but some browsers may report width 0 for a
working SVG without a size, and it would get a badge. Loading again is harmless there.

`loading="lazy"` goes away: it delays the icons, and browsers differ in what `complete` says about a
lazy image that has not started. The line budget rises from 450 to 460.

### 6. One log line per cycle

`icon refresh` with the number of links, addresses, fetched, failed and removed icons, the duration,
and a list of failures with host and reason. The level is info, because a site without a favicon is
normal; a database error is logged as an error.

An icon address can hold a secret in its path or query, and Go's HTTP errors contain the address. So
the reason is one of a few fixed texts (`timeout`, `certificate`, `blocked address`, `status 404`,
…), never the error itself.

## Risks / Trade-offs

- [Anybody who can open the page can make the server send GET requests to LAN hosts, including its
  own database host] → Status checks already allow this. Here only an image comes back to the page;
  the reason for a failure is only in the log. The remaining risk is a device that acts on a plain
  GET. Accepted for an app without a login on a LAN.
- [An image that only the server can reach becomes visible to everybody who can open the page] →
  Accepted; it requires that somebody enters its address.
- [IPv6 metadata addresses in private ranges are not blocked] → Accepted; the dashboard runs at home.
- [A new link shows its direct icon on the first load] → As today; later loads use the copy.
- [A changed icon shows up to a day late] → Accepted.
- [Sites see a daily request from the server, also when nobody opens the dashboard] → Accepted, and
  noted in the README.

## Migration Plan

Migration 006 only adds a table, and the first cycle after the start fills it. The previous version
ignores the table, so a rollback needs no database change.
