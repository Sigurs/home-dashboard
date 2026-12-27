# Spec Delta

## ADDED Requirements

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
