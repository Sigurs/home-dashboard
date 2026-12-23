# Spec Delta

## ADDED Requirements

### Requirement: Outdated live sections are marked

With JavaScript, when a refresh of a live section fails and its last successful update is at least
three refresh intervals and at least one minute ago, the section SHALL show "last updated N min
ago" and lose its colours. Each further failure SHALL update the text. The next successful refresh
SHALL remove both. The page load counts as an update. The text SHALL NOT move the section's
content, and the section's text SHALL keep a contrast of at least 4.5:1.

#### Scenario: server goes away

- **WHEN** the dashboard server stops while the page is open
- **THEN** within five minutes every live section says when it was last updated and has lost its
  colours, and the number of minutes grows while the server stays away

#### Scenario: single failure

- **WHEN** one refresh of a section fails and the next one succeeds
- **THEN** the section is never marked

#### Scenario: server comes back

- **WHEN** a section is marked and a refresh succeeds
- **THEN** the section shows the new content in colour and without the text

#### Scenario: error response

- **WHEN** refreshes of a section keep answering with an error status
- **THEN** the section keeps its last content and is marked like after a failed connection

### Requirement: A hanging refresh counts as failed

A refresh that has not completed within 10 seconds SHALL be abandoned and count as failed, and the
section SHALL be refreshed again after its interval.

#### Scenario: server accepts connections but does not answer

- **WHEN** the server stops answering without closing connections, and later answers again
- **THEN** the sections are marked in the meantime, and are updated and unmarked afterwards without
  a page reload

### Requirement: Edit mode does not mark sections

The pause of the refresh in edit mode SHALL NOT count as a failure. After edit mode ends, the next
refresh SHALL decide. While edit mode is on, a section marked before SHALL show its colours, so
that forms in it look and work as usual, and SHALL keep its text.

#### Scenario: long edit

- **WHEN** edit mode is on for ten minutes while the server is reachable, and is then turned off
- **THEN** no section is marked, neither during nor after edit mode

#### Scenario: server lost during edit mode

- **WHEN** the server goes away while edit mode is on, and edit mode is turned off after ten minutes
- **THEN** each section is marked when its first refresh after that fails
