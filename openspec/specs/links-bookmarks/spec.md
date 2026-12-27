# links-bookmarks Specification

## Purpose
The short links and bookmarks feature: the editable top bar of quick links and
the bookmark groups on the dashboard page, including validation, reordering,
icon fallback, export/import, first-run seeding and client-side search.

## Requirements

### Requirement: Link entry validation

The server SHALL accept a short link, bookmark or bookmark group only when its
URL parses as an absolute `http` or `https` URL and its title is 1–100
characters long. Any other URL scheme (for example `javascript:` or `data:`)
or an out-of-range title SHALL be rejected with a clear error, and no row SHALL
be written. Rejection applies to both form submissions and JSON API requests.

#### Scenario: non-http URL is rejected

- **WHEN** a client submits a short link or bookmark with URL
  `javascript:alert(1)`
- **THEN** the server rejects it with an error naming the problem
- **AND** no row is created

#### Scenario: empty or over-long title is rejected

- **WHEN** a client submits an entry with a title of 0 characters or more than
  100 characters
- **THEN** the server rejects it with an error and writes no row

#### Scenario: valid entry is stored

- **WHEN** a client submits an entry with an `https` URL and a 1–100 character
  title
- **THEN** the entry is stored and the client is redirected

### Requirement: Link entry CRUD

The server SHALL support creating, updating and deleting short links, bookmark
groups and bookmarks. Editing SHALL use plain HTML forms: the browser POSTs a
form and receives a redirect (POST-then-redirect), so the page works with
JavaScript disabled. Deletion SHALL require confirmation before the request is
sent (a confirm dialog); with JavaScript disabled the delete form still works.

#### Scenario: create, update and delete a short link

- **WHEN** a client creates a short link, updates it, and deletes it through
  the forms
- **THEN** each change is persisted and each response is a redirect to the
  index page

#### Scenario: deleting a group removes its bookmarks

- **WHEN** a bookmark group that contains bookmarks is deleted
- **THEN** the group and all of its bookmarks are gone

### Requirement: Reordering

The server SHALL provide `POST /api/shortlinks/order`,
`POST /api/groups/order` and `POST /api/bookmarks/order`, each accepting JSON
`{"ids":[…]}` giving the new order; the bookmark endpoint also accepts
`group_id` so a bookmark can be moved to another group. Each request SHALL
rewrite the `position` values in a single transaction.

#### Scenario: reorder within a group

- **WHEN** `POST /api/bookmarks/order` is sent with an ordered list of ids all
  belonging to one group
- **THEN** the bookmarks' positions match the order of `ids`, starting at 0

#### Scenario: move a bookmark across groups

- **WHEN** `POST /api/bookmarks/order` is sent with ids from another group and
  a target `group_id`
- **THEN** those bookmarks belong to the target group and their positions
  match the order of `ids`

#### Scenario: reordering is atomic

- **WHEN** a reorder request fails validation (unknown id)
- **THEN** no position is changed

### Requirement: Icon fallback

When an entry's `icon_url` is empty, the page SHALL use
`<origin>/favicon.ico` of the entry's URL as its icon address. The page SHALL
reference the stored copy of the icon when there is one, and the icon address
itself otherwise. When an icon image fails to load, the page SHALL show a
coloured first-letter badge instead, switched in by `app.js` (inline `onerror`
handlers are blocked by the Content-Security-Policy). This SHALL include icons
that failed before `app.js` ran.

#### Scenario: missing icon_url uses the origin favicon

- **WHEN** a short link with URL `https://example.com/app` and an empty
  `icon_url` is rendered and no copy of its icon is stored
- **THEN** its icon `src` is `https://example.com/favicon.ico`

#### Scenario: broken icon becomes a letter badge

- **WHEN** an icon image fails to load in the browser
- **THEN** the client replaces it with a coloured badge showing the entry
  title's first letter

#### Scenario: icon fails before the script runs

- **WHEN** an icon image has already failed when `app.js` starts
- **THEN** the client replaces it with the same badge

#### Scenario: icon still loading when the script runs

- **WHEN** an icon image is still loading when `app.js` starts and then loads
- **THEN** the icon stays and no badge appears

### Requirement: Export and import

The server SHALL serve `GET /api/export` returning JSON
`{"shortlinks":[…],"groups":[{"name":…,"bookmarks":[…]}],"todos":[{"title":…,"due_date":…,"priority":…,"done":…}]}`.
It SHALL accept `POST /api/import` with the same JSON shape and replace ALL
short links, groups and bookmarks with the imported data in a single
transaction. Todos are replaced only when the JSON carries a `todos` key:
a present key (even an empty array) replaces the stored todos in the same
transaction; an absent (or null) `todos` key leaves the stored todos
untouched, so exports from before todos existed keep working. Every
imported todo SHALL satisfy the todo validation rules (title 1–100
characters, priority high/medium/low, optional `YYYY-MM-DD` due date); a
todo failing validation SHALL reject the whole import the same way an
invalid link entry does, leaving all previous data untouched. The UI SHALL
ask for confirmation before importing.

#### Scenario: export then import round trip

- **WHEN** a client exports the current data (including todos) and imports
  it back into a replaced (empty or different) database
- **THEN** the exported and re-exported data are identical

#### Scenario: invalid import is rejected atomically

- **WHEN** `POST /api/import` receives JSON containing an entry that fails
  validation — a link entry with a bad URL or title, or a todo with an
  unknown priority, a malformed due date or an out-of-range title
- **THEN** the import fails with an error and the previous data, todos
  included, is untouched

#### Scenario: import with a todos key replaces todos

- **WHEN** `POST /api/import` receives valid JSON whose `todos` key holds
  an array differing from the stored todos (including an empty array)
- **THEN** the stored todos are replaced by the imported ones in the same
  transaction that replaces the links and bookmarks; an empty array clears
  them

#### Scenario: import without a todos key leaves todos untouched

- **WHEN** `POST /api/import` receives valid JSON with no `todos` key (an
  export from a version without todos)
- **THEN** the links and bookmarks are replaced and the stored todos are
  left exactly as they were

### Requirement: First-run seeding

When the short link and bookmark tables are empty, the server SHALL seed
example short links (ArgoCD, Notes, Chat) and one example bookmark group with
a few example bookmarks, so the page is never blank. Seeding SHALL NOT touch
non-empty tables.

#### Scenario: empty database gets examples

- **WHEN** the server starts (or the seed runs) against empty link tables
- **THEN** the three example short links and the example group with its
  bookmarks exist

#### Scenario: non-empty database is left alone

- **WHEN** the seed runs against tables that already contain rows
- **THEN** no rows are added or changed

### Requirement: Cross-site write protection

Every route that changes data SHALL be wrapped in the Go standard library's
`http.CrossOriginProtection`. A state-changing request from a different origin
SHALL be rejected with HTTP 403.

#### Scenario: cross-origin POST is forbidden

- **WHEN** a client sends a data-changing POST with an `Origin` header from
  another site
- **THEN** the response status is 403 and no data changes

#### Scenario: same-origin POST works

- **WHEN** a client sends the same POST with a same-origin `Origin` header
- **THEN** the request is processed normally

### Requirement: Top bar and edit mode

The page SHALL render a top bar (PLAN.md §7) containing the short links, a
search box, an edit-mode toggle (pencil icon) and an about placeholder. The
edit-mode toggle SHALL show and hide the add/edit/delete controls and drag
handles. In edit mode the top bar SHALL also show exactly one add control,
which opens the add-short-link form; while edit mode is off it SHALL show no
add control. Reordering by drag-and-drop SHALL use the vendored
SortableJS. Creating, editing and deleting entries SHALL work without
JavaScript (plain form posts); search filtering and drag-and-drop require
JavaScript.

#### Scenario: edit toggle reveals controls

- **WHEN** the user turns on edit mode
- **THEN** the add/edit/delete controls and drag handles become visible
- **AND** with JavaScript disabled the form-based editing still works

#### Scenario: no add control outside edit mode

- **WHEN** edit mode is off
- **THEN** the top bar shows no add control, and the edit-mode toggle is
  visible

#### Scenario: one add control in edit mode

- **WHEN** the user turns on edit mode, with or without JavaScript
- **THEN** the top bar shows one add control and the add-short-link form is
  closed
- **AND** clicking that control opens the form

### Requirement: Search

The search box SHALL be focusable with the "/" key. Typing SHALL filter the
visible bookmarks and short links. Enter SHALL open the first visible match in
a new tab with `noopener`, and SHALL NOT open a link hidden by the filter while
another one is visible. When only group names match, so that no link is visible,
Enter SHALL open the first bookmark of the first matching group that has one.
When nothing matches, the page SHALL use the configured web-search fallback
instead of a hardcoded third-party URL: the index page SHALL expose the
configured `websearch_url` (the owner's SearXNG base URL, from trusted
config) as a `data-websearch` attribute on the search input, and the client
SHALL open `<base>/search?q=<URL-encoded query>` (SearXNG's standard
endpoint) in a new tab with `noopener`. When `websearch_url` is unset or
empty, the attribute SHALL be empty and Enter with no match SHALL do
nothing: local filtering only, no requests to any third party.

#### Scenario: "/" focuses search and filters

- **WHEN** the user presses "/" and types into the focused search box
- **THEN** only entries whose title or URL match remain visible

#### Scenario: Enter opens the first match

- **WHEN** the search box has at least one visible match and the user presses
  Enter
- **THEN** the first match opens in a new tab with `noopener`
- **AND** the dashboard keeps the search text and the filter

#### Scenario: Enter skips a hidden bookmark of the same group

- **WHEN** a group holds "Go documentation" and then "PostgreSQL manual", the
  user searches for "PostgreSQL" and presses Enter
- **THEN** "PostgreSQL manual" opens, not the hidden "Go documentation"

#### Scenario: Enter when only a group's name matches

- **WHEN** the search text matches the name of a group with bookmarks, but no
  short link or bookmark, and the user presses Enter
- **THEN** the first bookmark of that group opens in a new tab

#### Scenario: Enter with no match uses the configured web search

- **WHEN** no entry is visible, `websearch_url` is configured, and the user
  presses Enter
- **THEN** the browser opens `<base>/search?q=<query>` in a new tab with
  `noopener`, with the query URL-encoded

#### Scenario: Enter with no match and no configured URL does nothing

- **WHEN** no entry is visible, `websearch_url` is unset or empty, and the
  user presses Enter
- **THEN** nothing happens and no request is made

#### Scenario: the page exposes the configured URL

- **WHEN** the index page is rendered with `websearch_url` set, and again
  with it unset
- **THEN** the search input carries `data-websearch="<url>"` in the first
  case and an empty `data-websearch` attribute in the second

### Requirement: Rejected link forms keep their input

With JavaScript, when adding or editing a short link, bookmark or bookmark group fails, the form
SHALL stay open with every field as typed and SHALL show the error as plain text inside the form,
announced to assistive technology. This applies to a validation error, a failed connection and an
unexpected response. A form SHALL NOT be sent again while a submission is in progress. Without
JavaScript, the redirect with the error on the page SHALL remain.

#### Scenario: rejected short link can be corrected

- **WHEN** the user submits the add-short-link form with a title and the URL `172.20.1.1:80`
- **THEN** the form stays open with both values and shows the validation error
- **AND** after the URL is corrected, submitting again stores the link and shows it on the page

#### Scenario: rejected edit keeps the typed values

- **WHEN** the user edits a bookmark, enters a URL that is rejected and saves
- **THEN** the form shows the error and the typed values, not the stored ones

#### Scenario: server cannot be reached

- **WHEN** the user submits a link form and the connection fails
- **THEN** the form says that the change could not be confirmed and keeps the input

#### Scenario: rejected form without JavaScript

- **WHEN** a link form that fails validation is submitted with JavaScript disabled
- **THEN** the browser is redirected to the index page, which shows the error

### Requirement: Edit mode survives a change

With JavaScript, when a form submitted in edit mode loads the page again, edit mode SHALL be on
after that load. This SHALL apply to one page load only: any other visit or reload SHALL start
with edit mode off. A cancelled submit, or a rejected one that stays on the page, SHALL NOT affect
a later page load. When the browser blocks site data, the change SHALL still be saved and edit
mode is off afterwards.

#### Scenario: several changes in a row

- **WHEN** edit mode is on and the user adds a bookmark, then edits a check, then deletes a short
  link
- **THEN** edit mode is on after each page load

#### Scenario: ordinary reload

- **WHEN** the user reloads the page after a change that kept edit mode on
- **THEN** the page starts with edit mode off and its sections refresh

#### Scenario: cancelled delete

- **WHEN** the user declines a delete prompt in edit mode and then reloads the page
- **THEN** the page starts with edit mode off

#### Scenario: rejected save

- **WHEN** a save in edit mode is rejected, the form stays open with its error, and the user then
  reloads the page
- **THEN** the page starts with edit mode off

#### Scenario: change outside edit mode

- **WHEN** the user acknowledges a new device while edit mode is off
- **THEN** edit mode is off after the page load

#### Scenario: site data blocked

- **WHEN** the browser blocks site data and the user saves a form in edit mode
- **THEN** the change is stored, the page loads with edit mode off, and search, refresh and
  reordering work

### Requirement: Stored icons are served by the dashboard

The server SHALL serve stored icons at `GET /icons/<hash>`, where the hash depends on the image
content, with the image's type and a cache lifetime of one year. The route SHALL answer 404 for
anything that is not the hash of a stored icon and SHALL NOT accept an address to fetch. Rendering
the page SHALL NOT wait for an icon to be fetched.

#### Scenario: stored icon

- **WHEN** the page is rendered with a link whose icon is stored
- **THEN** its icon `src` is `/icons/<hash>`, and that URL answers 200 with the image, its type and
  `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: changed icon

- **WHEN** a refresh stores a different image for a link
- **THEN** the page references a different `/icons/<hash>` URL

#### Scenario: unknown hash

- **WHEN** a client requests `/icons/` followed by an unknown hash or an address
- **THEN** the response status is 404 and the server contacts no other host

#### Scenario: icon site hangs

- **WHEN** the page is requested while an icon's site accepts connections but does not answer
- **THEN** the page is served without delay, with the icon's own address

#### Scenario: stored icons cannot be read

- **WHEN** the query for the stored icons fails while the page is rendered
- **THEN** the page is served with the icons' own addresses

### Requirement: Icons are fetched in the background

The server SHALL fetch the icons of all short links and bookmarks at startup and after a link is
created, edited or imported, and SHALL refresh each stored icon once it is 24 hours old. A failed
fetch SHALL be tried again within about an hour and SHALL leave a stored icon unchanged. Stored icons
that no link uses any more SHALL be removed. Fetching SHALL stop when the server shuts down.

#### Scenario: new link

- **WHEN** a short link is created and its site serves an icon
- **THEN** the icon is stored without a restart, and a later page load references the stored copy

#### Scenario: failed refresh

- **WHEN** the refresh of a stored icon fails
- **THEN** the page keeps referencing the stored icon, and the next hourly run tries again

#### Scenario: icon no longer used

- **WHEN** the only link using an icon is deleted, also when it was the last link of all
- **THEN** the stored icon is gone after the next run

### Requirement: Limits on fetched icons

The server SHALL store an icon only when the answer has status 200, is at most 256 KB, arrives within
5 seconds after at most 3 redirects, and is a PNG, JPEG, GIF, WebP, BMP or ICO image judging by its
content. SVG images SHALL NOT be stored.

#### Scenario: type is judged by content

- **WHEN** a site answers with an HTML page or an SVG image, declared as `image/png`
- **THEN** nothing is stored and the page references the icon's own address

#### Scenario: too large or too slow

- **WHEN** an answer is larger than 256 KB, also only after decompression, or does not complete
  within 5 seconds
- **THEN** nothing is stored

### Requirement: Icon requests are restricted

The server SHALL request icons only over `http` or `https` and only from addresses without a user
name or password. It SHALL NOT connect to loopback, link-local, unspecified or multicast addresses,
judged after name resolution. These rules SHALL also apply to each redirect. Requests SHALL carry no
cookies, credentials or `Referer` header, and certificates SHALL be verified.

#### Scenario: blocked address

- **WHEN** an icon address is `http://169.254.169.254/`, or a name that resolves to a loopback
  address, or redirects to one of these
- **THEN** the server does not connect to it and stores nothing

#### Scenario: private address

- **WHEN** an icon address is in a private range such as `192.168.0.0/16`
- **THEN** the icon is fetched and stored

#### Scenario: redirect to another scheme

- **WHEN** an icon request is redirected to an `ftp` or `file` address
- **THEN** the redirect is not followed and nothing is stored

#### Scenario: untrusted certificate

- **WHEN** a site's certificate is not trusted by the server
- **THEN** nothing is stored and the page references the icon's own address

### Requirement: Icon logging reveals no addresses

Each run SHALL write one log line with its counts, its duration and, per failure, the host and a
reason. The log SHALL NOT contain the path or query of an icon address, because these can hold
secrets.

#### Scenario: failed icon with a secret in its address

- **WHEN** the fetch of `https://example.com/icon.png?token=secret` fails for any reason
- **THEN** the log names `example.com` and the reason, and contains neither `icon.png` nor `secret`

### Requirement: One frame around the top bar

The top bar SHALL have a single frame. The short links and the search field in it SHALL have no
visible outline of their own, except on keyboard focus. The search field SHALL be recognisable by its
fill, and a short link SHALL get a fill while the pointer is over it.

#### Scenario: top bar at rest

- **WHEN** the page is shown without pointer or focus in the top bar, in edit mode or not
- **THEN** only the bar has an outline, and the search field has a soft fill

#### Scenario: pointer over a short link

- **WHEN** the pointer is over a short link
- **THEN** the link's area is filled

#### Scenario: keyboard focus

- **WHEN** a short link or the search field receives keyboard focus
- **THEN** an outline is visible around it

### Requirement: External links open in a new tab

Short links and bookmarks SHALL open in a new tab, with or without JavaScript, and the opened page
SHALL get no access to the dashboard's window. Links within the dashboard SHALL open in the same tab.

#### Scenario: short link or bookmark

- **WHEN** the user clicks a short link or a bookmark, with or without JavaScript
- **THEN** its address opens in a new tab without a `window.opener`
- **AND** the dashboard stays open in its own tab

#### Scenario: internal link

- **WHEN** the user follows the link to the about page, back to the dashboard, or to the JSON export
- **THEN** no new tab is requested
