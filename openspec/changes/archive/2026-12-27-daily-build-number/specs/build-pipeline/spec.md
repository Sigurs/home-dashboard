# Spec Delta

## MODIFIED Requirements

### Requirement: CI build version

The CI workflow SHALL give each run a version of the form
`YYYY.MM.DD-<hash>-<daily build number>`, for example `2026.12.28-0a1b2c3-2`:
the committer date in UTC of the commit being built, the first 7 characters of
its hash, and the number of commits on its first-parent history, itself
included, that have the same committer date in UTC. The number SHALL NOT depend
on the workflow's run number. The version SHALL contain no time of day. The
build, the image tag, the about page and the published tag SHALL all use this
version. The repository SHALL contain no version file.

#### Scenario: a commit made near midnight

- **WHEN** CI builds a commit whose committer date is 2026-12-28 in Helsinki
  but still 2026-12-27 in UTC
- **THEN** the version starts with `2026.12.27-`
- **AND** the commit is counted as a build of 2026-12-27

#### Scenario: a run is repeated

- **WHEN** a run is started again on a later day
- **THEN** it uses the same version as the first time

#### Scenario: the second build of a day

- **WHEN** a second pull request is merged with a merge commit on the same UTC
  day, whatever the number of commits on its branch
- **THEN** the version of that build ends with `-2`

#### Scenario: the first build of the next day

- **WHEN** the first pull request of the next UTC day is merged with a merge
  commit
- **THEN** the version of that build has the new date and ends with `-1`
