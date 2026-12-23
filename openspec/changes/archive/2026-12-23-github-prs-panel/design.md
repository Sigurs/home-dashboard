# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- `internal/mikrotik` already has the pattern this needs: a poller on the shutdown context that keeps a
  snapshot in memory behind a mutex, a client that never follows redirects and limits the body, and
  panel data built for a dumb template. `internal/links` renders all sections, inline and as fragments.
- Private values use `.secret` and `data-reveal`; `app.js` handles click, keyboard and refresh for any
  such element. `app.js` is at its limit of 450 lines, and this change needs none.
- The page has no login. Everyone who can reach it sees what the panel shows.
- The owner approved a fine-grained, read-only token owned by `Sigurs`. GitHub's documentation says
  such a token covers one owner's private repositories, always reads public ones, and lists calling the
  Checks API as not possible.

Verified on 2026-12-23 by the owner with a fine-grained token of `SigursAgent` (read-only Pull requests,
Actions, Commit statuses) on a private repository with five pull requests (task 1.1):

- The query of Decision 2 returns every field, also `mergeStateStatus` and reviews.
- `GET /repos/{owner}/{repo}/actions/runs?head_sha=…` and `GET /repos/{owner}/{repo}/commits/{sha}/status`
  answer 200.
- Everything below `commits` in the query is refused (`FORBIDDEN`), so neither the commit status nor
  `statusCheckRollup` can be read with GraphQL. `check-runs` answers 403.

GitHub describes `CLEAN` as "mergeable and passing commit status" and `UNSTABLE` as "mergeable with
non-passing commit status". A pull request with a failed run was `UNSTABLE`, a draft was `CLEAN`.

**Unverified:** the same with the token of `Sigurs`, which the owner creates for deployment.

## Goals / Non-Goals

**Goals:**

- No wrong `ready`, even for checks the token cannot see.
- Few requests, no stored data, no new pattern.

**Non-Goals:**

- Any write to GitHub. The client has one method for the fixed search query and two for reading
  the checks of a commit.
- Listing individual checks. The row shows one status and a short reason on hover.
- Private repositories of `SigursAgent`, which the token of `Sigurs` cannot read.

## Decisions

### 1. New package `internal/github`, in memory only

`client.go` (requests), `status.go` (pure function from an answer to a status), `poller.go`, `panel.go`,
next to a template `prs.html` and the fragment name `prs`. The last result lives in memory: after a
restart the first cycle fills it within seconds, so a table and migration would buy nothing.

### 2. One GraphQL request for the list

`POST {api_url}/graphql` with two searches per account:

    is:pr is:open archived:false sort:updated-desc user:<account>
    is:pr is:open archived:false sort:updated-desc author:<account>

Search texts go in as GraphQL variables, and account names are validated at startup. Fields per result:
`url`, `number`, `title`, `isDraft`, `createdAt`, `updatedAt`, `mergeable`, `mergeStateStatus`,
`headRefOid`, `author.login`, `repository { nameWithOwner isPrivate }`,
`latestOpinionatedReviews(first: 20, writersOnly: true) { nodes { state } }`, plus `issueCount` per search.

- **Duplicates** are removed by `url`.
- **Limits:** the first 50 results per search, without paging. After removing duplicates, the 50 most
  recently updated stay. If a search reports more than it returned, or more than 50 remain, the panel
  says that not all are shown. Paging would be code for a case where the panel is useless anyway.
- `latestOpinionatedReviews` instead of `reviewDecision`, because it does not depend on the repository
  requiring reviews.

Alternative: REST search plus one request per pull request. More requests for the same data.

### 3. Checks: workflow runs and commit statuses, confirmed by GitHub's own verdict

The obvious field, `statusCheckRollup`, is refused for the token (see Context). Allowing it would need at
least the permission to read the code of all repositories. Instead two requests per pull request give
the check state:

- **Commit statuses:** `GET {api_url}/repos/{owner}/{repo}/commits/{sha}/status`. `total_count` 0 means
  none; GitHub then still reports the state `pending`. Otherwise `failure` and `error` are failing,
  `pending` running, `success` passed, anything else unknown.
- **GitHub Actions:** `GET {api_url}/repos/{owner}/{repo}/actions/runs?head_sha={sha}&per_page=30`. Only
  the newest run per workflow and event counts. Not `completed` is running; `success`, `neutral` and
  `skipped` passed; `failure`, `timed_out`, `cancelled` and `startup_failure` failing; anything else,
  including `action_required`, unknown.

Combined: any failing → failing, else any running → running, else any unknown → unknown, else passed, or
none. If more than 30 runs exist and none is failing or running, the state is unknown. An error or
refusal for one pull request makes only its state unknown.

Checks by other apps stay invisible this way. `mergeStateStatus` closes the gap: GitHub calculates it
from all checks, so `UNSTABLE` without a failing or running check we can see becomes `status unknown`.

These requests are only sent when the checks can affect the status, so not for drafts, conflicts and
requested changes.

### 4. Status: first match wins

| # | Status | Condition | Mark |
| --- | --- | --- | --- |
| 1 | `draft` | `isDraft` | draft |
| 2 | `conflicts` | `mergeable` is `CONFLICTING` or `mergeStateStatus` is `DIRTY` | conflict |
| 3 | `changes requested` | a latest review is `CHANGES_REQUESTED` | comment |
| 4 | `checks failing` | check state failing | down |
| 5 | `checks running` | check state running | clock |
| 6 | `status unknown` | check state unknown; or `mergeable` is not `MERGEABLE`; or `mergeStateStatus` is `UNSTABLE`, `UNKNOWN`, missing or a value we do not know | unknown |
| 7 | `blocked` | `mergeStateStatus` is `BLOCKED` or `BEHIND` | warn |
| 8 | `ready` | `mergeStateStatus` is `CLEAN` or `HAS_HOOKS`, check state passed or none | check |

`ready` is the only status that needs positive answers from every source; new values from GitHub end in
row 6. A pull request without any checks is `ready` and says so in the hover text (owner's choice, to save space), because otherwise
repositories without CI would never show one. Right after a push, before GitHub has registered the runs,
a row can show this for one cycle.

GitHub calculates mergeability when asked, so `UNKNOWN` usually clears in the next cycle. We do not ask
again within a cycle.

Every status has its own icon, because the row shows no word next to it (owner's choice): `check`,
`warn`, `down`, `conflict`, `comment`, `unknown`, `clock` and `draft`, in the display order of the spec. The
word and the reason are the hover text, the word is the accessible name. Four of them are new, which makes
the theme version 1.1.0. On a touch screen there is no hover text. The title icon is the existing
`nc-icon-list`.

### 5. Requests: limits

- 10 s per request, 60 s per cycle, 4 MiB per answer. A larger answer is an error, not cut off. Checks still
  unread when the cycle ends are unknown.
- Requests run one after another, as GitHub recommends.
- Default interval 2 minutes: 30 GraphQL points and at most 50 × 2 × 30 = 3,000 REST requests per hour. The
  limits are 5,000 each per hour and shared by all of the owner's tokens. Realistic use is far lower.
- On status 403 or 429, `Retry-After`, or else `X-RateLimit-Reset` when `X-RateLimit-Remaining` is 0,
  pauses the poller until then. A GraphQL error of the type `RATE_LIMITED` arrives with status 200 and is
  treated the same.

### 6. Errors

| Case | Result |
| --- | --- |
| network error, timeout, not 200, invalid or too large JSON | failed cycle |
| `data` or one search missing | failed cycle: a partial list would look like merged pull requests |
| empty entry, or one with an unsafe link | row left out and counted as unreadable |
| field missing in an entry | `status unknown` for that row |

The panel shows fixed sentences ("GitHub rejected the token", "GitHub refused access", "GitHub's rate
limit is reached", "GitHub could not be reached", "GitHub sent an unexpected answer"), never text from
GitHub. Each cycle writes one log line with result, number of rows, ready and unknown rows, unreadable
entries, duration, remaining limit and, for GraphQL errors, their types. No titles, repository names or
bodies.

### 7. Configuration

`github.token`, `github.accounts`, `github.api_url`, `github.poll_interval`. `api_url` exists for the
mock API and accepts `http` for that reason; the README warns against it for real use. Missing settings
do not stop the server, because the panel is optional. An empty `accounts` list means "not configured".

`config.deploy.yaml` lists `Sigurs` and `SigursAgent`. `compose.deploy.yaml` passes `GITHUB_TOKEN`.

### 8. Token permissions

Resource owner `Sigurs`, all repositories, read-only: **Pull requests**, **Actions**,
**Commit statuses** (Metadata is added by GitHub). Nothing else, no account permissions. Task 1.1 confirmed
the list. Alternative: a classic token with `repo`, which reads everything but can also write everywhere.

### 9. Layout and markup

The section is the last card of the left column, one column wide, below the todos (owner's choice after
trying a two-column panel below the tiles). A row has two lines: status icon, repository, author and age, then the title. The list has a maximum height and
scrolls inside, so many pull requests do not push the rest away. It refreshes every 30 seconds from
memory, so a finished poll shows up quickly.

In every row the number is the link. For public repositories the title is part of it. For private ones
repository and title are two `.secret` elements with the same key, so one click shows both; only the title
is a keyboard control. They are not part of the link, because one element cannot be both. The key in `data-reveal` is the pull request's address, so that equal titles
do not reveal each other. The accessible name of the control says "private pull request" with its number,
not the title.

### 10. Tests

The mock data lives in `internal/mikrotik/fixtures`, the one source for `mockapi` and the tests, with times
relative to now. Failure cases (redirect, 401, rate limit, hanging, oversized, partial answers) use small
`httptest` servers in the package's own tests.

## Risks / Trade-offs

- [Everyone on the network can read private titles and repository names in the page source; blurring only
  guards against glances] → accepted by the owner; recorded in the README. The address also shows when
  hovering over the link.
- [The token of `Sigurs` behaves differently from the tested one] → failures end in `status unknown`, not
  `ready`; the owner compares the panel with GitHub after deployment.
- [A leaked token reads pull requests, workflow runs with their logs, and statuses of all repositories] →
  read-only, only from the environment, only sent to `api_url`, no redirects, never logged.
- [The token expires] → the panel says that GitHub rejected it; the README explains the renewal.
- [Private repositories of `SigursAgent` are missing without a hint] → noted in the README.
- [GitHub search can lag behind by a moment] → a merged pull request may stay for one cycle.

## Migration Plan

Create the token, add `GITHUB_TOKEN` to `.env.local`, then `./build.sh deploy`. Without the token the panel
says what is missing. Rollback: deploy the previous version; nothing is stored.
