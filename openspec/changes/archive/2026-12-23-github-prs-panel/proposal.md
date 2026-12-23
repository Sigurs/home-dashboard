# Proposal

## Why

Agents open pull requests in several repositories, and nothing shows in one place which of them are
waiting to be merged. The owner has to look through GitHub repository by repository.

## What Changes

- A new "Pull requests" panel lists the open pull requests in the repositories of the configured
  GitHub accounts, plus those the accounts opened elsewhere. Pull requests by bots are included.
- Each row shows the repository, number, title, author, age and one status as an icon. Those that are
  ready to merge come first. A status that could not be determined is never shown as ready.
- The panel is strictly read-only: rows link to the pull request on GitHub. There is no merge, close,
  approve, comment or any other action.
- The repository name and title of a pull request in a private repository are blurred until clicked.
- A new optional `github` section in the config file holds the token (`GITHUB_TOKEN`), the accounts,
  the API address and the poll interval. Without it the panel says that it is not configured.
- The local test stack gets fake GitHub data, so no token is needed to develop or test.

Out of scope: any action on a pull request, notifications, a summary tile, issues, GitHub Enterprise
links, editing the accounts on the page, storing pull requests in the database.

## Capabilities

### New Capabilities

- `github-prs`: which open pull requests are shown, what their status means, how the data is fetched
  and how the panel behaves when it is missing, old or incomplete.

### Modified Capabilities

- `config`: the optional `github` section; `GITHUB_TOKEN` joins the secrets and the example files.
- `dashboard-server`: the pull request panel joins the live sections.
- `build-pipeline`: the mock API serves GitHub data; the smoke test requests the new fragment.

## Impact

- New package `internal/github` and template `web/templates/prs.html`.
- Changed: `internal/config`, `internal/links/links.go`, `cmd/dashboard/main.go`,
  `internal/mikrotik/fixtures`, `web/templates/index.html`, `web/static/app.css`, `build.sh`, the
  config and compose files, `README.md`, `NOTES.md`. Four new icons in the theme folder (version 1.1.0). No change to `app.js`.
- No new dependency and no database migration.
- New outbound connection: the server calls `api.github.com` with a read-only token.
- The owner creates a fine-grained token and adds it to `.env.local`.
