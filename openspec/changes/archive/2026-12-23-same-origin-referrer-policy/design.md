# Design

## Context

`http.CrossOriginProtection` (`Check` in the pinned Go 1.27 image) decides on
`Sec-Fetch-Site` when it is present. Otherwise it allows a request without
`Origin`, or one whose `Origin` host equals the `Host` header, and rejects the
rest. Browsers send `Sec-Fetch-Site` only to https and localhost, so on plain
http elsewhere `Origin` alone decides, and `no-referrer` turns it into `null`
for form posts. Script posts use `fetch` in its default CORS mode, where the
referrer policy does not affect `Origin`, so they already work.

## Goals / Non-Goals

**Goals:** browser-submitted forms work on plain http under any name.

**Non-Goals:** changing the cross-site protection, adding trusted origins, or
supporting proxies that rewrite `Host` over plain http.

## Decisions

1. **`Referrer-Policy: same-origin`.** It is the strictest policy that keeps
   the real `Origin` on same-origin posts while sending no `Referer` to other
   origins. `strict-origin-when-cross-origin` would also fix the forms, but
   tells every linked site the dashboard's address.
2. **Keep rejecting `Origin: null`.** Rejected alternative: trusting it.
   Sandboxed iframes on hostile sites send `null`, so that would defeat the
   CSRF defence.
3. **Test the protection in `internal/links`.** Its tests already cover a
   matching `Origin` without `Sec-Fetch-Site` (`TestSameOriginPOSTWorks`) and a
   foreign one (`TestCrossOriginPOSTForbidden`). Only `null` is missing, so the
   latter test gets it as a second origin.

## Security check

The policy governs only what our own pages send. A hostile page sets its own
policy, so what it can send, and the answer it gets, does not change.

| Setup | Before | After |
| --- | --- | --- |
| `/api/import` from its form, plain http by name or IP | 403 | works; it is an ordinary urlencoded form post on a protected route |
| `/api/import` as JSON from curl, no `Origin` | works | unchanged |
| https proxy, `Host` preserved or not | works, `Sec-Fetch-Site: same-origin` decides | unchanged |
| https proxy that strips `Sec-Fetch-Site`, `Host` preserved | 403 (`null`) | works, `Origin` matches `Host` |
| https proxy that strips it, `Host` rewritten | 403 (`null`) | 403, `Origin` does not match `Host` |
| plain http proxy, `Host` rewritten | 403 (`null`) | 403, as script posts already get |

No row gets worse.

## Risks / Trade-offs

- [Requests to the dashboard itself now carry a `Referer`, so a proxy in front
  may log page addresses such as `/?error=…`] → Accepted: the proxy already
  sees those addresses as requests. The dashboard does not log `Referer`.
- [An already open page keeps the old policy] → It is fixed by the next reload.
