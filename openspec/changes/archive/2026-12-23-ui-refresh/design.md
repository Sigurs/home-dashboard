# Design

## Context

See proposal.md for the motivation. Constraints that shape the approach:

- The CSP is `style-src 'self'`, so inline styles do not work. Meter widths
  cannot come from a `style` attribute.
- Live panels are replaced every 10 to 60 seconds, so styling must not depend on
  state added by JavaScript.
- Earlier owner decisions stay: three equal columns with content-sized cards, a
  page that fits a normal window, no underlined links, edit mode that does not
  change the layout, blurred private values, and todo controls that are always
  visible.
- `TestTheme` requires the fifteen palette colours as properties and no colour
  literals elsewhere.

What makes the current page look dated: large bold purple headings on every box
(and larger still on phones), mixed emoji and text glyphs, thin striped chart
bars, `--comment` grey text at 2.8:1 contrast, default-size form fields, a bare
line of numbers for host metrics, uneven gaps on phones, and an empty lower half.

## Goals / Non-Goals

**Goals:**

- One calm visual system, where colour mostly means something.
- A theme another project can use without reading the dashboard's code.

**Non-Goals:**

- Options beyond the custom properties, or a component library.
- Replacing the layout or the server-side rendering.

## Decisions

### 1. A pixel-art street in Tokyo at night is the scene (owner's decision)

The owner chose a night city to go with Tokyo Night. The first mockup used a
generated skyline of rectangles, and the owner rejected it: "It's not pixel art -
just squares." The scene is now one composed picture: a back street after rain,
with a shrine gate, flats with laundry, a ramen shop with a cat on its roof and a
lattice tower behind it, a vending machine, a bar under stacked neon signs, a coin
laundry, a hotel, a passing train and a convenience store, joined by poles and
overhead wires.

- 880x300 pixels and 43 colours, taken from six ramps of eight steps around the
  Tokyo Night colours. The ramps shift in hue as well as brightness.
- Objects are placed by hand. Lamps, shop windows and neon signs light the walls
  and pavement near them, with dithered edges, and reflect in the wet road.
- It is stored as an indexed PNG of 24 kB. The drawing script stays out of the
  repository; the PNG is the source from here on.
- It is scaled in whole steps with `image-rendering: pixelated`: 2 on phones, 3 up
  to 2640 px, then 4, 5 and 6. The sky's top row has the page's background colour,
  so any window height works.
- The ramen shop is the focal point. On narrow windows the picture is centred on
  it; on wide ones it lands in the free space under the left column. Phones get
  room below the last panel so it is visible at the end of the page.
- It is fixed to the window, so a long page scrolls over it.
- A second image holds the 233 pixels that change: the cat's tail, one window and
  the tower's beacon. They switch a few times in 14 seconds without fading, and
  not at all under `prefers-reduced-motion`.

Alternatives: the rejected skyline; or existing artwork under CC0, such as
"Warped City" by ansimuz or "City parallax pixel art" by Gustavo Saraiva, both on
OpenGameArt. They are good but show a generic or science-fiction city, and using
third-party art is the owner's decision.

### 2. Two stylesheets, one theme folder

`web/static/night-city/` holds `night-city.css`, `scene.png`, `scene-2.png`,
`icons.svg`, `README.md` and `DESIGN.md`. It knows nothing about checks, prices or
routers. `app.css` keeps the page grid, charts, todo and check rows, and edit
mode, and takes every colour from the theme.

- All classes start with `nc-` and all properties with `--nc-`. The palette is
  renamed for this reason: `--bg` or `--border` would clash in other projects.
- Base element styles apply only inside `class="nc"`.
- Everything is inside one cascade layer, so an app's own rules always win and no
  `!important` is needed. Browsers that support the `:has()` the page already
  relies on also support layers.
- The version is in the CSS header, in `--nc-version` and in the README.

**How other tools use it: copy the folder.** The dashboard's copy is the original.
Copies are not edited; a change is made here, the version is raised and the folder
is copied again. Alternatives: a separate repository or package, worth it once
several tools need frequent updates; or loading it from the dashboard's address,
which would make every tool depend on the dashboard and break a strict CSP.

### 3. Panels: a thin line with the title set into it (owner's decision)

The first mockup had rounded cards with a gradient, a light top edge and a soft
shadow. The owner rejected them as generic. Three replacements were drawn on the
full page, and the owner chose C and asked for icons in its titles:

- **A, pixel frame:** two-pixel frame with open corners and the title in a strip.
- **B, neon sign:** no frame, a coloured line on top of each panel. Livelier, but
  the colours compete with the ones that carry meaning, such as red for down.
- **C, terminal (chosen):** a flat fill, a one-pixel square line, and the title in
  blue monospace with its pixel icon, set into the top line. The quietest, and the
  one that leaves most of the street visible.

C is the theme's only panel style; there is no switch. Buttons, fields, pills and
tiles use the same line. The main button is flat blue. Checkboxes are two pixels
thick and show a blue square when ticked. Popovers have a two-pixel blue frame with
open corners, because they float over other panels and must stand out. There is no
gradient, blur or soft shadow.

The title is a label on top of the line, so a panel must not clip its overflow; the
wifi table scrolls in its own box instead. A group's edit controls sit at the right
end of the same line, so edit mode does not move the content.

Panels are 92% opaque (94% on phones). Titles and popovers are opaque because they
cover a line or other text. `prefers-reduced-transparency` makes panels solid.

Contrast is calculated against the brightest pixel in the scene, so it holds
wherever a panel sits. Secondary text uses a new lighter property, `--nc-muted`;
`--nc-comment` stays for lines only. The results are in tasks.md, task 4.6.

### 4. System fonts

System UI font for text and system monospace for numbers, with a smaller scale:
18 px page title, 14 px monospace panel titles, 15 px body, 13 px secondary.
Alternative: ship a font such as Inter or a pixel font. It would look the same on
every device but adds a third-party file, its license and 50 kB or more.

### 5. Host metrics are `<meter>` elements

`<meter value low="74.5" high="89.5" optimum="0">` (yellow from 75 and red from 90;
Chromium and Firefox disagree about a value equal to a limit, hence the halves) needs no inline style, works
without JavaScript and is read out by screen readers. A repeating mask turns the
bar into pixel blocks. The number always stands next to it. The full disk list
stays in the tooltip. A value that is not reported shows "—" and no meter, and a
failed read keeps today's message. Alternative: SVG bars built in Go, which need
more code and separate accessibility text.

`CheckStatus` gets a list of three metrics, each a label and a percentage;
`MetricsText` then only carries the failure message.

### 6. Status marks and icons

Up is a small square, warning a triangle, down a cross, unknown a hollow square.
They keep the current `title` and `aria-label`. All icons are 8x8 tiles in one
`icons.svg`, shown at 16 or 24 px as a CSS background, which a strict CSP allows
and which also works from a local file. Icon-only buttons keep their
`aria-label`. Alternative: an icon font or library, which is a dependency.

### 7. Charts

- Price bars touch each other, so the curve reads as one shape. The current time
  is a light line and midnight a dashed one. The colours stay tied to the price
  class. Green and yellow look alike to some colour-blind readers, so the bar
  height, the tooltip and the text label carry the same information.
- Download is a filled area and upload a line, because cyan and magenta alone are
  too close for some colour-blind readers. The rates above double as the legend.
- Between 801 and 1100 px the page has two columns: with three, names in the check
  and todo rows broke into single letters.
- A chart grows, up to a limit, when its card's row is taller than its content.

### 8. A description for other tools (owner's request)

`DESIGN.md` in the theme folder describes the mood, the rules, every property and
component with an example, how to draw matching pixel art, and a prompt for an AI
assistant. It is written for a reader who does not know the dashboard. `README.md`
stays the short usage note. A test compares the properties, values and class names
in `DESIGN.md` with the stylesheet, so the two cannot drift apart unnoticed.

### 9. Interaction

Hover is a faint background or text colour change. Focus is a 2 px cyan outline on every
control. On phones the tiles form two columns, and a todo
puts its date, priority and actions on a second line.

## Risks / Trade-offs

- [Rows with metrics are taller, so many SNMP hosts may push the page past one
  window] → the main area already scrolls, and the check is part of the tasks.
- [The scene distracts from content] → it is mostly dark, sits below or behind
  92% opaque panels, and hardly moves. If it is still too busy, raising
  `--nc-panel`'s opacity is a one-line change.
- [Changing the artwork later needs a pixel editor] → it is one indexed PNG, and
  the scene can be swapped without touching the CSS if its size stays the same.
- [Copies of the theme drift] → version marker, and the README says not to edit a
  copy.
- [Browsers style `<meter>` differently] → Chromium and Firefox are covered with
  their own rules. Safari uses the same rules as Chromium but was not tested; if
  it ignores them, it shows its standard meter next to the same number.
- [Browsers keep the old stylesheet] → reload without cache once after deploying.

## Migration Plan

Nothing is stored, so deploying the new image is the whole migration and
deploying the previous image is the rollback.
