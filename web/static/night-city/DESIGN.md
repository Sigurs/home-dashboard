# The night-city design

This describes night-city 1.2.0: the look of a family of personal tools. It is
written for a developer or an AI assistant who wants to give another app the same
look and knows nothing about the tools that already have it. `README.md` is the
short version; `night-city.css` is the truth, and this text follows it.

## The idea

A quiet terminal window in front of a back street in Tokyo, at night, after rain.
The street is real pixel art, with neon, a ramen shop and a cat on a roof. The
app floats in front of it on flat, dark, slightly see-through panels with thin
square lines. The interface stays calm and exact, and the warmth comes from the
picture behind it and from small pixel icons.

It should feel simple, a little nostalgic and cared for. It is not a retro
computer costume: text is set in a normal, readable font, and things work the
way people expect.

## Principles

1. **Colour means something.** Text and lines are grey-blue. Green, yellow, red
   and orange are for states only. Blue is the one accent.
2. **Flat and square.** One fill, one thin line, square corners.
3. **One step of emphasis at a time.** A title is set apart by colour and font, not
   also by size and weight.
4. **Content first.** The picture shows where the page has no content. It never
   sits behind text without a panel in between.
5. **Pixels in whole steps.** Pixel art is scaled by whole numbers and never
   smoothed. Everything drawn in pixels has the same visible pixel size nearby.
6. **Still by default.** A few pixels in the scene change now and then. Nothing else
   moves on its own.

**Avoid:**

- gradients, glows, rounded cards, soft shadows and blurred glass: they make it
  look like any other template
- status colours as decoration, such as a red heading or a different colour for
  every panel
- emoji or icons from another set next to the pixel icons
- pixel fonts for text
- a "skyline" of random rectangles with dots for windows: a scene needs a place,
  a light source and objects a person can name
- underlined links, large bold headings and boxes inside boxes

## Colours

The first fifteen are the Tokyo Night palette.

| Property | Value | Use |
|---|---|---|
| `--nc-bg` | `#1a1b26` | Tokyo Night background; not used by the theme itself, for your own opaque boxes |
| `--nc-bg-dark` | `#16161e` | text on a blue button; solid panels when transparency is reduced |
| `--nc-bg-hl` | `#292e42` | Tokyo Night highlight, for your own opaque boxes |
| `--nc-border` | `#414868` | every line: panels, controls, checkboxes |
| `--nc-fg` | `#c0caf5` | main text |
| `--nc-fg-dim` | `#a9b1d6` | text on small labels, less important numbers |
| `--nc-comment` | `#565f89` | thin lines in charts. Too dark for text |
| `--nc-blue` | `#7aa2f7` | panel titles, main button, ticked boxes, meters, popover frame |
| `--nc-cyan` | `#7dcfff` | hover, keyboard focus, download |
| `--nc-green` | `#9ece6a` | good, up, cheap |
| `--nc-yellow` | `#e0af68` | warning, soon |
| `--nc-orange` | `#ff9e64` | high priority |
| `--nc-red` | `#f7768e` | down, error, overdue |
| `--nc-magenta` | `#bb9af7` | second data series, upload |
| `--nc-teal` | `#73daca` | spare accent, for badges |

These are derived from it:

| Property | Value | Use |
|---|---|---|
| `--nc-muted` | `#9aa3ce` | secondary text: labels, units, descriptions, placeholders |
| `--nc-line` | `rgba(122, 162, 247, 0.16)` | lines between table rows |
| `--nc-hover` | `rgba(122, 162, 247, 0.1)` | background of the row under the pointer |
| `--nc-track` | `rgba(122, 162, 247, 0.16)` | empty part of a meter; background of a small label |
| `--nc-well` | `#11121a` | inside of a ticked box; background of long quoted text |
| `--nc-panel` | `rgba(22, 22, 32, 0.92)` | panel fill: 92% opaque |
| `--nc-popover` | `#1a1b28` | opaque fill of popovers, titles and alerts |
| `--nc-sky` | `#12121b` | page background; must equal the top row of the scene |

Use the properties, never the values, and add no colours of your own. If an app
needs another shade, derive it from these in one place.

## Type and space

| Property | Value | Use |
|---|---|---|
| `--nc-gap` | `1rem` | space between panels and around the page |
| `--nc-pad` | `1rem` | space inside a panel |
| `--nc-px` | `2px` | one pixel of popover frames, checkboxes and meters |
| `--nc-scene-px` | `3px` | size of one scene pixel; whole numbers only |
| `--nc-scene-focus` | `440` | scene column shown in the middle of the window |
| `--nc-font` | `Inter, system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", sans-serif` | all text |
| `--nc-mono` | `ui-monospace, SFMono-Regular, "JetBrains Mono", Menlo, Consolas, monospace` | numbers and panel titles |
| `--nc-version` | `"1.2.0"` | the theme's version |

| Text | Size | Style |
|---|---|---|
| Page title (`h1`) | 1.125rem | semibold, main text colour |
| Panel title (`nc-title`) | 0.875rem | semibold, monospace, blue |
| Body | 0.9375rem | line height 1.5 |
| Group heading (`h3`) | 0.75rem | semibold, capitals, spaced 0.06em, secondary colour |
| Labels, secondary text | 0.8125rem | secondary colour |
| Headline number (`nc-stat-value`) | 1.1875rem | semibold |
| Small label (`nc-tag`) | 0.75rem | |

Numbers that people compare use `nc-num`: monospace with equal digit widths.
Controls are at least 2rem high, icon buttons 1.75rem, list rows 2.125rem.
Panels are as tall as their content. Do not stretch them to fill the window; the
free space is where the street shows.

## Page

```html
<link rel="stylesheet" href="night-city/night-city.css">
<link rel="stylesheet" href="app.css">
...
<body class="nc">
  <header class="nc-topbar">
    <span class="nc-icon nc-icon-city nc-icon-l" aria-hidden="true"></span>
    <h1>Shelf</h1>
    <a class="nc-iconbtn nc-end" href="/about" aria-label="About"><span class="nc-icon nc-icon-info" aria-hidden="true"></span></a>
  </header>
  <main class="nc-stack">...</main>
</body>
```

`nc` switches the theme on and styles plain links, headings, buttons and fields.
`nc-topbar` is the header, `nc-stack` puts panels below each other with the normal
gap, and `nc-end` pushes an item to the right. For columns, write your own grid
with `gap: var(--nc-gap)`.

## Components

**Panel.** Flat fill, a one-pixel line, and the title set into the top line with
its icon. Do not set `overflow` on a panel: it would cut the title off. Put wide
content in a scrolling box inside it.

```html
<section class="nc-panel">
  <h2 class="nc-title"><span class="nc-icon nc-icon-list" aria-hidden="true"></span>Items</h2>
  <p class="nc-muted">Nothing here yet.</p>
</section>
```

**Buttons.** Plain buttons are outlined. `nc-primary` is the one main action of a
form. `nc-iconbtn` is a square button around one icon, for a `button`, `a`, `label`
or `summary`; it always needs an `aria-label`.

```html
<button type="submit" class="nc-primary">Save</button>
<button type="button">Cancel</button>
<button type="button" class="nc-iconbtn" aria-label="Delete Drill"><span class="nc-icon nc-icon-trash" aria-hidden="true"></span></button>
```

**Form.** Label above field, one column. A ticked box shows a blue square.

```html
<form class="nc-form">
  <label>Name<input name="name" required></label>
  <label>Place<select name="place"><option>Garage</option></select></label>
  <label><input type="checkbox" name="notify"> Tell me when it runs low</label>
  <p class="nc-alert" role="alert">Name is required.</p>
  <button type="submit" class="nc-primary">Add item</button>
</form>
```

**List.** Rows light up under the pointer. `nc-tag` is a small label.

```html
<ul class="nc-list">
  <li class="nc-row">
    <span class="nc-icon nc-icon-up" role="img" aria-label="up"></span>
    Web server <span class="nc-tag">home</span> <span class="nc-num nc-end">12 ms</span>
  </li>
</ul>
```

**Table.** Thin lines between rows, no outer frame.

```html
<table class="nc-table">
  <thead><tr><th>Item</th><th>Amount</th></tr></thead>
  <tbody><tr><td>Drill</td><td class="nc-num">2</td></tr></tbody>
</table>
```

**Headline number.** For a row of tiles at the top of a page.

```html
<div class="nc-panel nc-stat">
  <span class="nc-icon nc-icon-l nc-icon-bolt" aria-hidden="true"></span>
  <span class="nc-stat-value nc-num">5.78 c/kWh</span>
  <span class="nc-stat-label">normal</span>
</div>
```

**Meter.** A bar of pixel blocks, always next to its number. This one
turns yellow at 75 and red at 90. The halves matter: browsers disagree about a value
that is equal to `low` or `high`. Leave `low`, `high` and `optimum` out for a bar that stays blue.

```html
<meter class="nc-meter" min="0" max="100" low="74.5" high="89.5" optimum="0"
  value="43" aria-label="Memory"></meter>
```

**Pill link.** `nc-chip`, for short links or filters in the header.

```html
<span class="nc-chip"><a href="/notes">Notes</a></span>
```

**Popover.** Opaque, with a two-pixel blue frame whose corners are open. It opens
from a `details` element, so it needs no JavaScript. The parent needs
`position: relative`.

```html
<details class="menu">
  <summary class="nc-iconbtn" aria-label="Edit Drill"><span class="nc-icon nc-icon-pencil" aria-hidden="true"></span></summary>
  <form class="nc-popover nc-form">...</form>
</details>
```

**Hidden control.** `nc-sr` hides an element from view but not from the keyboard
or a screen reader. A `label` right after a hidden checkbox shows its focus.

## Icons and states

Icons are 8x8 pixels, shown at 16 px. Add `nc-icon-l` for 24 px, or `nc-icon-s` for
8 px. Write `nc-icon nc-icon-` followed by the name:

`city`, `bolt`, `globe`, `pulse`, `wifi`, `chip`, `device`, `check`, `list`, `book`,
`plus`, `pencil`, `trash`, `info`, `more`, `grip`, `undo`, `refresh`

Status marks differ in shape, so they work without colour: `up` is a green square,
`warn` a yellow triangle, `down` a red cross and `unknown` a hollow square. For work in
progress there are `conflict`, two red arrowheads facing each other, `comment`, a yellow
speech bubble, `clock` in cyan and `draft`, a dashed grey square.

| State | How it looks |
|---|---|
| Pointer over a link or button | cyan text; buttons get a cyan line |
| Pointer over a row | faint blue background |
| Keyboard focus | cyan outline, 2 px, with a 2 px gap |
| Pressed | moves down by 1 px |
| Empty | one short sentence in secondary text, no picture |
| Error | `nc-alert` with what went wrong |
| Value not known | an em dash (—), never 0 |

**Charts.** Draw them flat, on the panel, without a box. Use blue for one series.
For two, make one a filled area in cyan and the other a line in magenta, so that
they differ without colour. Mark the current moment with a line in the main text
colour. Use green, yellow and red only if the values really are good or bad, and
say so in text as well.

## The scene

`scene.png` shows the street: 880x300 pixels in 43 colours. The page draws it, fixed
to the bottom of the window behind everything. `scene-2.png` holds the few pixels
that differ in a second frame. There is nothing to add to the HTML.

- It is scaled in whole steps: 3 on normal windows, 2 on phones, and up to 6 on
  very wide ones, so it always covers the width.
- `--nc-scene-focus` picks what is in the middle. The ramen shop is at 255, the bar
  and laundry at 440. Choose what lands in your page's free space.
- Phones get 15rem of space below the content, so that the street shows at the end.
- The top row of the picture has the colour `--nc-sky`, so the sky continues to any
  height.

An app can bring its own picture of the same size and keep the CSS. It should
be the same city at the same hour: another street, a station, a rooftop.

## Drawing new pixel art

1. Choose one real place and one main subject, then add things that belong there.
   Place every object by hand.
2. Draw at the final size, one pixel at a time. Never shrink or rotate a larger
   picture, never smooth edges, and never mix pixel sizes.
3. Use few colours: ramps of about eight steps around the Tokyo Night colours. Dark
   steps lean towards blue and violet, light ones towards the lamp's colour.
4. Decide where the light comes from. Signs and windows light the walls and ground
   next to them; everything else stays dark. Wet ground repeats the lights, broken
   into short lines.
5. Use a checkered (dithered) edge between two tones in the sky and in pools of
   light. Avoid it on small objects.
6. Give surfaces a texture: brick, tiles, shutters, railings. Vary the outlines of
   buildings with tanks, antennas, wires and stairs.
7. Keep the upper half quiet and dark. That is where the panels are.
8. Check it at its real size. If someone cannot name the place and three objects,
   it is not finished.

**Icons:** 8x8 pixels, at most three palette colours, no outline, recognisable
at 16 px. Add the tile at the right end of `icons.svg`, widen the file by 8, and add
a class that sets `--nc-i` to its position. `--nc-size` sets the shown size; keep it
to multiples of 8.

## Accessibility

- Text on panels has a contrast of at least 4.5:1, even over the brightest pixel of
  the scene. This holds for every text colour above except `--nc-comment`.
- Never rely on colour alone. Add a shape, a number or a word.
- Every icon without text next to it needs an `aria-label`; decorative icons get
  `aria-hidden="true"`.
- Keep the focus outline. Everything must work with the keyboard.
- With reduced motion, the scene stands still. With reduced transparency, panels are
  solid. Do the same for anything you add.
- Lines around fields are deliberately faint, so every field needs a visible label
  or a placeholder.

## Add it to an app

1. Copy the `night-city` folder next to the app's static files.
2. Link `night-city.css` first and the app's own stylesheet after it.
3. Put `class="nc"` on `<body>`.
4. Replace the app's boxes, buttons, lists and icons with the components above, and
   delete the old styles for them.
5. Keep only layout and app-specific parts in the app's stylesheet. Its rules always
   win over the theme, which sits in a cascade layer.
6. Check it at 390 px and at full width, with the keyboard only, and with a
   strict `default-src 'self'` policy.

Do not edit the copied folder. Changes belong in the original.

## Prompt for an AI assistant

```text
Restyle this app with the night-city theme in the folder night-city/.
Read night-city/DESIGN.md completely first, then night-city/night-city.css.

- Link night-city.css before the app's own stylesheet and put class="nc" on <body>.
- Use the theme's components and icons. Do not edit the theme folder.
- Put only layout and app-specific styles in the app's stylesheet, and use the
  --nc- properties for every colour. Add no gradients, rounded corners, soft
  shadows, blur, emoji, web fonts or new dependencies.
- Use green, yellow, red and orange only for states, and always with text or a
  different shape.
- Change the look only. Keep every feature, route and form field.
- When done, look at screenshots at 390 px and 1500 px width, and check keyboard
  focus and text contrast. Tell me what you could not check.
```
