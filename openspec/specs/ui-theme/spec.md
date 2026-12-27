# ui-theme Specification

## Purpose
A small visual theme that gives the dashboard and the owner's other personal
tools the same look: Tokyo Night colours, flat see-through panels with thin square
lines and a pixel-art street at night.

## Requirements

### Requirement: Self-contained theme folder

The theme SHALL be one folder of plain CSS and image files that another project can
use by copying it, linking its stylesheet and setting one class on the page body.
It SHALL need no build step, JavaScript, web font or request to another host, and
SHALL NOT contain names or rules specific to the dashboard.

#### Scenario: used by a different tool

- **WHEN** a page outside the dashboard links a copied, unchanged theme folder
  and uses only the theme's classes
- **THEN** its header, panels, form, table, icons and background are fully styled

#### Scenario: strict content security policy

- **WHEN** such a page is served with `Content-Security-Policy: default-src 'self'`
- **THEN** it renders completely and the browser reports no policy violation

### Requirement: Safe to combine with other styles

Every class and custom property the theme defines SHALL carry the theme's prefix,
and its element styles SHALL apply only inside a page that opts in. A project's
own rules SHALL take precedence over the theme's without raised specificity.

#### Scenario: page that does not opt in

- **WHEN** a page links the stylesheet without the opt-in class
- **THEN** its elements keep their own appearance

#### Scenario: project overrides a component

- **WHEN** a project's stylesheet sets a property on a theme class with a single
  class selector
- **THEN** the project's value applies

### Requirement: Version and usage note

The theme SHALL state its version in its stylesheet and in a README in the same
folder. The README SHALL explain how to use the theme, list its classes and say
how copies are updated.

#### Scenario: versions agree

- **WHEN** the theme folder is inspected
- **THEN** the stylesheet and the README state the same version

### Requirement: Design description

The theme folder SHALL contain a description of the design for a reader who does not
know the dashboard: its principles and what to avoid, every custom property with its
value and meaning, each component with an example, how to place the scene and draw
matching pixel art, the accessibility rules, how to add the theme to a project, and
a prompt for an AI assistant. It SHALL agree with the stylesheet.

#### Scenario: description matches the stylesheet

- **WHEN** the description is compared with the stylesheet
- **THEN** every class and custom property it names exists there
- **AND** every custom property and class the stylesheet defines is described, with
  the same value for each property

### Requirement: Night-city background

A themed page SHALL show an original pixel-art scene of a city street at night, in
Tokyo Night colours, at the bottom of the window behind all content. It SHALL be
enlarged only by whole numbers without smoothing, stay in place while the page
scrolls, cover the full width of any window, and never intercept clicks.

#### Scenario: long page on a phone

- **WHEN** a page longer than the window is scrolled on a narrow screen
- **THEN** the scene stays at the bottom of the window behind the panels
- **AND** its main subject is visible below the last panel at the end of the page

#### Scenario: very wide window

- **WHEN** the window is 3440 px wide
- **THEN** the scene reaches both edges without repeating
- **AND** every one of its pixels is a sharp square of the same size

### Requirement: One shape language

In the theme's own styles, panels, buttons, form fields and tiles SHALL share flat
fills and square one-pixel lines, without gradients, blurred shadows or rounded corners. A panel's title SHALL
be set into its top line with a pixel icon. Popovers SHALL have a stronger frame
than the panels they cover.

#### Scenario: components side by side

- **WHEN** a page that overrides none of these styles shows a titled panel with a form, a button and an open popover
- **THEN** the panel, the form fields and the button have the same thin square line
- **AND** the panel's icon and title interrupt its top line
- **AND** the popover is set apart by its frame colour

### Requirement: Readable text

Text on panels SHALL have a contrast of at least 4.5:1 against its background,
also where a panel covers the brightest part of the scene. Popovers SHALL be
opaque.

#### Scenario: worst-case contrast

- **WHEN** contrast is calculated for each text colour on a panel over the
  brightest colour in the background art
- **THEN** every result is at least 4.5:1

### Requirement: Respect for user preferences

Animation SHALL be limited to a few small background details and SHALL be off when the
user prefers reduced motion. Panels SHALL be solid when the user prefers reduced
transparency. Every interactive control SHALL show a visible outline on keyboard
focus.

#### Scenario: reduced motion

- **WHEN** the system asks for reduced motion
- **THEN** nothing on the page is animated by the theme

#### Scenario: keyboard focus

- **WHEN** a link, button or field receives keyboard focus
- **THEN** an outline is visible around it
