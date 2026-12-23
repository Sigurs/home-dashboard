# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
