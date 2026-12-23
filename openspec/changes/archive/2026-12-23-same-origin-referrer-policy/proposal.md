# Proposal

## Why

When the page is opened over plain http under a hostname or IP other than
localhost, every form the browser submits itself gets a 403: the todo done
toggle, deletes, import, and all forms without JavaScript.
`Referrer-Policy: no-referrer` makes the browser send `Origin: null` with those
posts, and browsers omit `Sec-Fetch-Site` on such pages, so the cross-site
protection sees a foreign origin.

## What Changes

- The `Referrer-Policy` header changes from `no-referrer` to `same-origin`.
  The dashboard's own form posts then carry their real `Origin`. Requests to
  other sites still carry no `Referer`, so outgoing links still don't reveal
  the dashboard's address.
- The cross-site protection is unchanged; `Origin: null` stays rejected.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dashboard-server`: the "Security headers" requirement names the new value
  and what it must achieve.

## Impact

- `internal/web/server.go` (one value) and its test; a wider cross-origin test
  in `internal/links/links_test.go`.
- `PLAN.md` §6 and `NOTES.md`.
- No change to routes, database, configuration or dependencies.
