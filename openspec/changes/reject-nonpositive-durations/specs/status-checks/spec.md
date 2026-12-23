# Spec Delta

## ADDED Requirements

### Requirement: Check durations are positive

A check's interval and timeout SHALL each be greater than zero. Creating, updating or testing a
check with another value SHALL be rejected as a client error whose message names the field and the
value, without storing anything or connecting to the target.

#### Scenario: zero or negative interval

- **WHEN** a check is created or updated with the interval `0s` or `-5s`
- **THEN** the save is rejected with a message naming the interval, and nothing is stored

#### Scenario: zero or negative timeout

- **WHEN** a check is created or updated with the timeout `0s` or `-1s`
- **THEN** the save is rejected with a message naming the timeout, and nothing is stored

#### Scenario: test of a check

- **WHEN** a test is requested for a check with the interval or timeout `0s`
- **THEN** the answer is 400 with the message that saving it would give, and no connection is made

### Requirement: A stored check that cannot run does not affect the rest

A stored check whose interval or timeout is zero or negative SHALL NOT be run, and SHALL be logged
as an error naming the check, the field and the value. The server and all other checks SHALL keep
running. The check SHALL stay listed on the panel, where it can be edited and deleted.

#### Scenario: server starts with such a check

- **WHEN** the server starts and one stored check has the interval `0s`
- **THEN** the server keeps running, the other checks write results, and this check writes none

#### Scenario: check is corrected

- **WHEN** the owner changes the interval of such a check to a positive duration and saves
- **THEN** the check starts running without a server restart

#### Scenario: check is deleted

- **WHEN** the owner deletes such a check
- **THEN** it is removed, and the other checks keep running
