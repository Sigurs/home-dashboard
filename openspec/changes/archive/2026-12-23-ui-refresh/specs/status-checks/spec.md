# Spec Delta

## ADDED Requirements

### Requirement: Check state is readable without colour

The mark in front of a check SHALL have a different shape for up, warning, down
and unknown, in addition to its colour, and SHALL carry the state as text for
assistive technology.

#### Scenario: checks in different states

- **WHEN** the panel shows an up, a warning, a down and an unknown check
- **THEN** the four marks differ in shape
- **AND** each has a text label naming the check and its state
