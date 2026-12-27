## ADDED Requirements

### Requirement: Names and prices fit their column

In windows at least 375 px wide the names of the status checks, also in edit mode, and the titles of the todos
SHALL wrap between words; only a word longer than the space for it SHALL break. In edit mode a check's row SHALL
hide its sparkline to make room. With three columns the "Cheapest" table SHALL NOT make the main area scroll
sideways.

#### Scenario: edit mode in a narrow column

- **WHEN** edit mode is on, a check is named "Raspberry Pi" and the window is 390, 1279 or 1280 px wide
- **THEN** no word of the name is broken, and the row shows the latency, the uptime and the edit controls

#### Scenario: leaving edit mode

- **WHEN** edit mode is turned off
- **THEN** the sparklines are visible again

#### Scenario: a todo in the narrowest of three columns

- **WHEN** the todo "Test the backup restore" has a due date and the priority medium, and the window is 1280 px wide
- **THEN** its title wraps between words only

#### Scenario: cheapest hours in the narrowest of three columns

- **WHEN** the window is 1280 px wide
- **THEN** the "Cheapest" table is inside its panel and the main area does not scroll sideways

## MODIFIED Requirements

### Requirement: Router panel placement

In windows at least 1280 px wide the Internet panel SHALL be directly below the
electricity panel, with new devices below it and wifi clients beside both,
starting level with Internet. From 801 to 1279 px wifi clients SHALL be directly
below the pull request panel, with only the normal gap between them, and status
checks, electricity, Internet and new devices SHALL be stacked on the right, each
as tall as its content, whatever the height of the left column. In both, wifi
clients SHALL be as tall as its content, and opening a list in a router panel
SHALL NOT change the size or position of any other panel. In narrower windows the
order SHALL be Internet, wifi clients, new devices.

#### Scenario: wide window

- **WHEN** the index page is shown 1280 or 1440 px wide
- **THEN** Internet is directly below the electricity panel, new devices is
  below Internet, and wifi clients is beside them, level with Internet

#### Scenario: opening the client list

- **WHEN** the wifi client list is opened in a window 1440 or 1000 px wide
- **THEN** only the wifi clients panel changes its size

#### Scenario: medium window

- **WHEN** the index page is shown 1000 or 1279 px wide
- **THEN** wifi clients is on the left, directly below the pull request panel,
  and status checks, electricity, Internet and new devices are stacked in that
  order on the right

#### Scenario: medium window with a short left column

- **WHEN** the index page is shown 1000 px wide and the pull request panel ends
  above the end of the electricity panel
- **THEN** the space between the pull request panel and wifi clients is the
  normal gap between panels

#### Scenario: medium window with a long left column

- **WHEN** the index page is shown 1000 px wide and the pull request panel ends
  below the end of the new devices panel
- **THEN** status checks, electricity, Internet and new devices keep the height
  of their content, with the normal gap between them

#### Scenario: narrow window

- **WHEN** the index page is shown 400 px wide
- **THEN** Internet, wifi clients and new devices are stacked in that order

### Requirement: Panels in the first row are not clipped

The title, the "last updated" text, the edit controls and the focus outlines of a panel directly
below the top bar SHALL be fully visible while the page is not scrolled.

#### Scenario: outdated panel in the first row

- **WHEN** the status checks panel is marked as outdated in a window 390, 1000, 1279, 1280 or 1440 px wide
- **THEN** its title, with the count, and its "last updated" text are fully visible and do not overlap

#### Scenario: edit controls in the first row

- **WHEN** edit mode is on and a control of the first bookmark group has keyboard focus
- **THEN** the control and its outline are fully visible
