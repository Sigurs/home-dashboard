# Spec Delta

## MODIFIED Requirements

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
