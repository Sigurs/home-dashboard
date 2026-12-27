# Design

## Context

`Poller.PollOnce` runs only in the poller's own goroutine, and `/fragment/prs` reads its stored result. A poll
is one search plus up to two requests per pull request, one after the other: usually a few seconds, at most
60. The HTTP server has no write timeout. The title is in `index.html`, outside the refreshed part.

## Goals / Non-Goals

**Goals:** a current list after one click, with no more load on GitHub than needed.

**Non-Goals:** progress display, a queue, a configurable gap, changes to the regular interval.

## Decisions

**One mutex gives single flight.** Both the timer and the button go through:

```go
// cycle runs one poll, or none if the last one ended less than gap ago. A
// caller that waited for a running poll therefore returns with its result.
func (p *Poller) cycle(ctx context.Context, gap time.Duration) {
	p.running.Lock()
	defer p.running.Unlock()
	if time.Since(p.lastEnd) < gap {
		return
	}
	p.PollOnce(ctx)
	p.lastEnd = time.Now()
}
```

`run` calls `cycle(ctx, 0)`. `Refresh(ctx)` returns if GitHub is not configured, else calls
`cycle(context.WithoutCancel(ctx), manualGap)`. `running` guards `lastEnd`; the existing `mu` still guards the
result and is not held during a poll, so pages load as usual. Rejected: signal channels to the poller's
goroutine, which need extra state to tell waiting callers when the poll they joined has ended.

**`context.WithoutCancel`** (standard library: keeps the values of a context, drops its cancellation) lets the
poll finish when the browser leaves. `PollOnce` sets its own 60 s limit. On shutdown the process ends without
waiting for it; nothing is written to disk.

**The gap is 10 seconds**, a constant. It is needed twice: waiting callers rely on it, and the page has no login
while GitHub's 5,000 requests per hour are shared by all of the owner's tokens. Without it a loop of requests
could use them up in minutes when many pull requests are open. 10 s allows 360 polls per hour, which fits
the limit up to about 6 pull requests whose checks are read. Above that a constant loop reaches the limit, and
the pause applies. 30 s would protect better, but a click after a merge would more often show the old state.

**The request waits for the poll.** `POST /prs/refresh`, wrapped in `s.cop`, calls `Refresh` and answers 303 to
`/`. No status or polling endpoint is needed.

| Case | Result |
|---|---|
| GitHub slow | the icon stays dimmed, at most 60 s, or twice that if a regular poll starts in between |
| GitHub hangs or fails | the search fails after 10 s at most; the panel shows the existing error note |
| Rate-limit pause | `PollOnce` returns at once; its stored error already names the limit |
| Not configured | nothing is sent; 303 |

**Markup.** A `form` is not allowed inside `h2`, but a `button` is, and it can name its form:

```html
<h2 class="nc-title">…Pull requests
	{{if .PRs.Configured}}<button form="prs-refresh" class="nc-iconbtn" aria-label="Refresh pull requests" title="Refresh">…</button>{{end}}
</h2>
<form id="prs-refresh" method="post" action="/prs/refresh"></form>
```

The form is inside the same `if`. `github.Panel` gets the field `Configured`. `app.css` makes the button 1.5rem
in the title, with a negative margin so that the title keeps its height, and dims it while `aria-busy` is set.
It is not `disabled`, which would drop the keyboard focus.

**Script.** In the refresh loop the fetch-and-swap part of `poll` becomes `update`, which the timer calls unless
edit mode is on. The submit handler of `<fragment>-refresh`, if that form exists, sends the POST with a 65 s
timeout, then calls `update`. Edit mode does not stop it: this panel has no edit forms. If the POST fails, the
existing note element says "could not refresh"; the next successful update removes it. The fetch follows the
redirect and ignores the page it gets: one wasted render, but no special case for redirects. This adds about 20
lines, so the line budget of `app.js` rises from 460 to 480.

**Icon.** `refresh` at position 25, one open circle with an arrowhead, in the grey of the other control icons
(`#a9b1d6`), so that it differs from the `undo` arrow. `icons.svg` becomes 208 wide. A new class makes it 1.2.0:

```
..####.#
.#....##
#....###
#.......
#......#
#......#
.#....#.
..####..
```

**No logging change.** Each poll already writes its one line, and the request log has the path, status and duration of
each `POST /prs/refresh`, including those that caused no poll.

## Risks / Trade-offs

Checked against the OWASP Top 10. The request carries no input that is used: GitHub's address and the redirect
target are fixed, so there is no injection, request forgery to other hosts or open redirect. The token and
error texts are handled as before.

- [Everyone who can open the page can trigger requests to GitHub; the cross-origin check stops other sites, not
  scripts in the network] → Bounded by single flight, gap and pause. What remains: a constant loop can use up the hourly
  limit when many pull requests are open, which also affects the owner's other tokens. Accepted for a page
  without a login.
- [A client can hold many waiting requests open] → Each ends with the poll. The server has no connection limit
  today either.
- [A refresh that joins a running poll can miss a change made after that poll's search] → A click 10 s later shows
  it.
- [A timed fragment fetch that started just before the poll ended can arrive last and show the old list] → The next one,
  30 s later, corrects it.
