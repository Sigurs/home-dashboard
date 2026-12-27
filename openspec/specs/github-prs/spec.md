# github-prs Specification

## Purpose
Shows the owner in one place which open GitHub pull requests exist in their projects and which of
them can be merged, without being able to change anything on GitHub.

## Requirements

### Requirement: Listed pull requests

The panel SHALL list every open pull request that is in a repository owned by a configured account or
was opened by one, as far as the token can read it. Pull requests by bots SHALL be included and
archived repositories left out. Each pull request SHALL appear once.

#### Scenario: opened by an agent in the owner's repository

- **WHEN** one configured account opens a pull request in a repository of another configured account
- **THEN** it is listed exactly once

#### Scenario: opened in someone else's repository

- **WHEN** a configured account has an open pull request in a public repository of another owner
- **THEN** it is listed

#### Scenario: opened by a bot

- **WHEN** Dependabot opens a pull request in a repository of a configured account
- **THEN** it is listed

### Requirement: Row content

A row SHALL show the repository, number, title, author, time since the pull request was opened and
its status. The status SHALL be an icon with a different shape for every status, whose hover text and
accessible name give it in words. All text from GitHub SHALL be shown
as text, never interpreted as HTML.

#### Scenario: title containing HTML

- **WHEN** a title is `<img src=x onerror=alert(1)>`
- **THEN** the row shows these characters and the page contains no such element

#### Scenario: deleted author

- **WHEN** GitHub returns no author
- **THEN** the row shows `ghost` as the author

### Requirement: Read-only

The panel SHALL link each row to its pull request on GitHub and SHALL offer no action on it: no merge,
close, approve, comment or edit. The dashboard SHALL have no route that triggers one, and SHALL send
GitHub only requests that read.

#### Scenario: opening a pull request

- **WHEN** the owner clicks the number of a listed pull request
- **THEN** its page on GitHub opens

#### Scenario: no controls

- **WHEN** the panel is rendered, in edit mode or not
- **THEN** it contains no form and no control other than links, the reveal of private values and the
  manual refresh

### Requirement: Safe links

A link SHALL only be rendered when its address is an `https` address on the host `github.com`. A pull
request with any other address SHALL be left out and counted as unreadable.

#### Scenario: unexpected address

- **WHEN** the API returns the address `javascript:alert(1)` or `https://github.com.evil.example/x`
- **THEN** the page does not contain that address and the panel says that one pull request could not
  be read

### Requirement: Status meaning

Each row SHALL show the first status that applies, in this order: `draft`, `conflicts`,
`changes requested`, `checks failing`, `checks running`, `status unknown`, `blocked`, `ready`.
`blocked` means GitHub refuses the merge for a rule of the repository, such as a missing review or an
outdated branch.

#### Scenario: draft with failing checks

- **WHEN** a draft has failing checks
- **THEN** its status is `draft`

#### Scenario: conflicts and running checks

- **WHEN** a pull request has merge conflicts and running checks
- **THEN** its status is `conflicts`

#### Scenario: review missing

- **WHEN** the checks passed and the repository requires a review that is missing
- **THEN** its status is `blocked`

#### Scenario: a reviewer asked for changes

- **WHEN** the latest review of a reviewer with write access asks for changes
- **THEN** its status is `changes requested`

### Requirement: Ready is never assumed

`ready` SHALL only be shown when GitHub reports the pull request as mergeable without restrictions and
the checks were read and none is failing, running or unknown. In every other case that no other status
explains, the status SHALL be `status unknown` with the reason on hover.

#### Scenario: all good

- **WHEN** GitHub reports no restriction and all checks passed or were skipped
- **THEN** the status is `ready`

#### Scenario: no checks at all

- **WHEN** GitHub reports no restriction and the commit has no checks
- **THEN** the status is `ready` and its hover text says that there are no checks

#### Scenario: GitHub is still calculating

- **WHEN** GitHub reports the mergeability as unknown
- **THEN** the status is `status unknown`

#### Scenario: checks cannot be read

- **WHEN** the token may not read the checks of a pull request, or reading them fails
- **THEN** the status is `status unknown`

#### Scenario: a check that is not visible to the token

- **WHEN** GitHub reports that not all checks passed, but every check the dashboard can read did
- **THEN** the status is `status unknown`

### Requirement: Order

Rows SHALL be ordered by status: `ready`, `blocked`, `checks failing`, `conflicts`,
`changes requested`, `status unknown`, `checks running`, `draft`. Within a status the most recently
updated SHALL come first.

#### Scenario: ready ones first

- **WHEN** a ready pull request is older than one with failing checks
- **THEN** the ready one is listed above it

### Requirement: Private repositories are blurred

For a pull request in a private repository, the repository name and title SHALL be blurred until
clicked, with the same mechanism as the public IP. A revealed value SHALL stay revealed across
refreshes until the page is loaded again. Number, author, age and status SHALL stay visible, and the
hidden text SHALL NOT appear in a label or hover text.

#### Scenario: private pull request

- **WHEN** the panel lists a pull request of a private repository
- **THEN** its repository and title are blurred, and one click or key press shows both

#### Scenario: refresh after revealing

- **WHEN** the owner revealed a row and the panel refreshes
- **THEN** the row is still revealed

### Requirement: Limits

The panel SHALL show at most 50 pull requests, the most recently updated. When more exist than are
shown, it SHALL say so.

#### Scenario: too many

- **WHEN** GitHub reports more open pull requests than the panel received or shows
- **THEN** the panel says that not all are shown

### Requirement: Polling

The server SHALL ask GitHub at startup and then once per poll interval, independent of page views, and
stop on shutdown. Only a manual refresh SHALL cause a poll in between, and it SHALL NOT stop or delay the
regular ones beyond its own duration. Every request and every cycle SHALL have a time limit and every answer
a size limit. When GitHub reports an exceeded rate limit, the server SHALL not ask again before the time
GitHub names.

#### Scenario: several open browsers

- **WHEN** five browsers show the dashboard and none asks for a manual refresh
- **THEN** GitHub receives as many requests as with none

#### Scenario: GitHub does not answer

- **WHEN** GitHub accepts the connection and never answers
- **THEN** the cycle ends as failed and the next one runs as planned

#### Scenario: rate limit

- **WHEN** GitHub answers that the limit is exceeded for 10 more minutes
- **THEN** no request is sent for 10 minutes and the panel names the reason

### Requirement: Failed update keeps the last result

When a cycle fails, the panel SHALL keep showing the last result with a note that names the reason in
plain words and the age of the data. Before the first success it SHALL show only the reason. The rest
of the page SHALL not be affected.

#### Scenario: GitHub unreachable after a success

- **WHEN** GitHub cannot be reached and the last success was 12 minutes ago
- **THEN** the rows stay and the panel says that the update failed and the data is 12 minutes old

#### Scenario: token rejected

- **WHEN** GitHub answers that the token is invalid or expired
- **THEN** the panel says that GitHub rejected the token

#### Scenario: after the next success

- **WHEN** a cycle succeeds after a failure
- **THEN** the note is gone

### Requirement: Incomplete answers are visible

When GitHub answers with only some of the pull requests readable, the panel SHALL show those and say
how many could not be read. When a whole search is missing from the answer, the cycle SHALL count as
failed.

#### Scenario: one unreadable entry

- **WHEN** the answer holds three pull requests and one entry without data
- **THEN** three rows are shown and the panel says that one pull request could not be read

#### Scenario: missing search

- **WHEN** the answer lacks the result of one search
- **THEN** the previous result stays with the note of a failed update

### Requirement: Empty and unconfigured states

The panel SHALL distinguish between no open pull requests, no result yet, and missing configuration,
and in the last case name the missing setting. Without a token or without accounts the server SHALL
send nothing to GitHub.

#### Scenario: nothing open

- **WHEN** the last cycle succeeded and found nothing
- **THEN** the panel says that there are no open pull requests

#### Scenario: accounts without a token

- **WHEN** accounts are configured and the token is empty
- **THEN** the panel says that `GITHUB_TOKEN` is not set and no request is sent

#### Scenario: no accounts

- **WHEN** no accounts are configured
- **THEN** the panel says that it is not configured and no request is sent

### Requirement: The token stays secret

The token SHALL be sent only to the configured API address and never after a redirect. It SHALL NOT
appear in logs, error messages or pages. Logs SHALL NOT contain titles or repository names either.

#### Scenario: redirect

- **WHEN** the API answers with a redirect to another host
- **THEN** no request goes to that host and the cycle counts as failed

#### Scenario: failed cycle

- **WHEN** a cycle fails for any reason
- **THEN** neither the log line nor the page contains the token

### Requirement: Manual refresh

When GitHub is configured, a refresh control SHALL directly follow the panel's title, be usable with the
keyboard and have an accessible name. Using it SHALL make the server ask GitHub at once and, when the poll has
ended, SHALL update only this panel, also in edit mode. Until then the control SHALL be dimmed and
ignore further use. Without JavaScript it SHALL lead back to the page with the new result.

#### Scenario: after a merge

- **WHEN** the owner merged a listed pull request on GitHub, the last poll ended more than 10 seconds ago, and
  the owner uses the refresh control
- **THEN** the pull request leaves the list as soon as GitHub has answered, and no other panel changes

#### Scenario: GitHub fails

- **WHEN** the poll of a manual refresh fails
- **THEN** the panel shows the same note as after a failed regular poll, and the control can be used again

#### Scenario: dashboard not reachable

- **WHEN** the control is used with JavaScript and the dashboard does not answer
- **THEN** the panel keeps its content and says that it could not be refreshed

#### Scenario: without JavaScript

- **WHEN** the control is used with JavaScript disabled
- **THEN** the server answers with a 303 redirect to the index page after the poll

#### Scenario: not configured

- **WHEN** the token or the accounts are missing
- **THEN** the page has no refresh control, and a refresh request sends nothing to GitHub

### Requirement: Manual refresh is limited

A manual refresh SHALL NOT start a second poll while one is running, but wait for that one. It SHALL send
nothing during a rate-limit pause or within 10 seconds of the end of the last poll; the panel then shows the
stored result. A poll SHALL continue when the browser that asked for it goes away. A request from
another site SHALL be rejected with HTTP 403.

#### Scenario: several requests at once

- **WHEN** several browsers ask for a refresh while a poll, regular or manual, is running
- **THEN** GitHub receives the requests of that one poll only, and every browser gets its result

#### Scenario: again within 10 seconds

- **WHEN** a refresh is asked for 5 seconds after a poll ended
- **THEN** nothing is sent to GitHub and the panel shows the result of that poll

#### Scenario: rate limit

- **WHEN** a refresh is asked for during a pause that GitHub demanded
- **THEN** nothing is sent to GitHub and the panel says that the rate limit is reached

#### Scenario: browser goes away

- **WHEN** the page is closed during a manual refresh
- **THEN** the poll ends normally and its result is stored

#### Scenario: another site

- **WHEN** a page of another site sends the refresh request
- **THEN** the response status is 403 and nothing is sent to GitHub

### Requirement: Pull requests open in a new tab

The link of every listed pull request, private or not, SHALL open in a new tab, with or without
JavaScript, and the opened page SHALL get no access to the dashboard's window.

#### Scenario: public and private pull request

- **WHEN** the owner clicks the link of a pull request in a public or a private repository
- **THEN** its page on GitHub opens in a new tab without a `window.opener`
- **AND** the dashboard stays open in its own tab
