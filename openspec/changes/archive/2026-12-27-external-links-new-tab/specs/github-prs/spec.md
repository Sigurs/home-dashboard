# Spec Delta

## ADDED Requirements

### Requirement: Pull requests open in a new tab

The link of every listed pull request, private or not, SHALL open in a new tab, with or without
JavaScript, and the opened page SHALL get no access to the dashboard's window.

#### Scenario: public and private pull request

- **WHEN** the owner clicks the link of a pull request in a public or a private repository
- **THEN** its page on GitHub opens in a new tab without a `window.opener`
- **AND** the dashboard stays open in its own tab
