# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
