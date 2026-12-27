# Tasks

## 1. Links

- [x] 1.1 Add `target="_blank" rel="noopener"` to the short link and bookmark links in `web/templates/index.html`. Verify: `TestIndexPage` checks both seeded kinds for the attributes, and that the about and export links have no `target`.
- [x] 1.2 Add the same to both links in `web/templates/prs.html`. Verify: the literal link in `internal/github/github_test.go` (`#7`, private) is updated, a public link is checked too, and the test passes.

## 2. Search

- [x] 2.1 Reproduce the wrong match before changing `app.js`: in `localhost/home-dashboard-visual:local`, with `tools/visual/cdp.py`, the seed data and a real key event, search for "PostgreSQL" and press Enter. Verify: the browser goes to `go.example.com`, the hidden bookmark. Keep the script out of the repository.
- [x] 2.2 Pick the link as in design.md. Verify with the same script: "PostgreSQL" opens `postgresql.example.com`; the name of that group, which matches no bookmark or short link, opens `go.example.com`, its first bookmark.
- [x] 2.3 In `web/static/app.js`, open that link with `window.open(…, "_blank", "noopener")`. Verify with the same script: Enter on a match opens one new tab, the dashboard tab stays, and the search text is kept.

## 3. Final check

- [x] 3.1 Verify in the same Chromium: clicks on a short link (also beside its text), a bookmark and a pull request open a new tab with `window.opener` null; the edit controls of a short link still work; about and export open no new tab.
- [x] 3.2 Run `./build.sh lint`, `./build.sh test` and `./build.sh visual`. Verify: all pass.
