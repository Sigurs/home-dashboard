# Spec Delta

## ADDED Requirements

### Requirement: Check can be tested before saving

With JavaScript, the check add and edit forms SHALL offer a test control that runs the check once
with the values in the form and shows its state (up, warn or down, by the same rules as the
panel), latency and detail as plain text inside the form, announced to assistive technology. The
form SHALL stay open and unchanged. Without JavaScript the control SHALL NOT be shown.

#### Scenario: working target

- **WHEN** the owner fills in a reachable target and presses Test
- **THEN** the form shows "up" with the latency and detail, and all values stay as typed

#### Scenario: unreachable target

- **WHEN** the owner presses Test for a tcp target where nothing listens
- **THEN** the form shows "down" with the connection error

#### Scenario: form changed after a test

- **WHEN** a field changes while a test runs or after its result is shown
- **THEN** no result for the earlier values is shown

#### Scenario: dashboard cannot be reached

- **WHEN** the owner presses Test and the request to the dashboard fails
- **THEN** the form says that the test could not be run

### Requirement: Test uses the rules of a saved check

A test SHALL use the same defaults, validation and check code as a saved check, with two
exceptions: the name may be empty, and a name that is already taken is not an error. Invalid
values SHALL be answered with status 400 and the validation message, without connecting to the
target. SNMP metrics SHALL NOT be read.

#### Scenario: invalid target

- **WHEN** a test is requested for an http check with target `172.20.1.1:80`
- **THEN** the answer is 400 with the message that saving it would give

#### Scenario: empty name

- **WHEN** a test is requested with an empty name and otherwise valid values
- **THEN** the check runs and its result is returned

#### Scenario: SNMP switched on

- **WHEN** a test is requested with SNMP on and a valid SNMP host
- **THEN** the check runs and nothing is sent to the SNMP host

### Requirement: Test stores nothing

A test SHALL NOT create or change a check, write a result row or affect the running checks. The
target SHALL NOT be written to the log.

#### Scenario: nothing is left behind

- **WHEN** a test has run
- **THEN** the stored checks and results are the same as before, and the scheduler was not signalled

### Requirement: Tests are limited

The test route SHALL refuse cross-origin requests with status 403. Connecting and waiting for the
answer SHALL each end after the check's timeout, at most 10 seconds. At most four tests SHALL run
at a time; a further one SHALL be answered with status 429 and a message. An HTTP or TCP test
SHALL stop when the client disconnects.

#### Scenario: long timeout

- **WHEN** a test with a timeout of 10 minutes is run against a server that never answers
- **THEN** the test ends as down at the 10-second limit, and the detail names that limit

#### Scenario: too many tests

- **WHEN** four tests are running and another is requested
- **THEN** it is answered with 429 at once, and tests are accepted again when one has ended

#### Scenario: cross-origin request

- **WHEN** a test request arrives with a cross-origin Origin header
- **THEN** the answer is 403 and no connection to the target is made

### Requirement: Test answer reveals no more than a saved check

The answer to a test SHALL hold only the state, the latency and the first 200 characters of the
detail a saved check would show, plus a note when the 10-second limit cut the timeout.

#### Scenario: response body is not returned

- **WHEN** an http target answers with a body
- **THEN** the test's answer contains the response status and nothing of the body
