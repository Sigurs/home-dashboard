# Spec Delta

## MODIFIED Requirements

### Requirement: Router panel placement

In windows wider than 1100 px the Internet panel SHALL be directly below the
electricity panel, with new devices below it and wifi clients beside both,
starting level with Internet. From 801 to 1100 px wifi clients SHALL be directly
below the pull request panel, with only the normal gap between them, and status
checks, electricity, Internet and new devices SHALL be stacked on the right, each
as tall as its content, whatever the height of the left column. In both, wifi
clients SHALL be as tall as its content, and opening a list in a router panel
SHALL NOT change the size or position of any other panel. In narrower windows the
order SHALL be Internet, wifi clients, new devices.

#### Scenario: wide window

- **WHEN** the index page is shown 1440 px wide
- **THEN** Internet is directly below the electricity panel, new devices is
  below Internet, and wifi clients is beside them, level with Internet

#### Scenario: opening the client list

- **WHEN** the wifi client list is opened in a window 1440 or 1000 px wide
- **THEN** only the wifi clients panel changes its size

#### Scenario: medium window

- **WHEN** the index page is shown 1000 px wide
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
