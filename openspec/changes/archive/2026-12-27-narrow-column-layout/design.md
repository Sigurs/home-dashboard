# Design

## Context

See proposal.md for the problem. Everything was measured in a copy of the project with the mock data of
`./build.sh visual`, in one browser session that moved the breakpoint and the window width. The font there, DejaVu
Sans, is wide, so most real fonts leave more room.

Three columns, edit mode. "Longest" is the table with the longest possible text ("12.52 · expensive"); its panel has
16 px of padding, so the text leaves the panel only above that.

| Window | Broken words in check names | the same, no sparkline | Broken words in todos | Table too wide by | Longest |
| --- | --- | --- | --- | --- | --- |
| 1101 px | all 7 names | none | "backup", "restore" | 29 px | 66 px |
| 1150 px | 6 names | none | none | 13 px | 50 px |
| 1200 px | 4 names | none | none | 0 | 33 px |
| 1250 px | "Raspberry", "Assistant" | none | none | 0 | 17 px |
| 1280 px | "Raspberry" | none | none | 0 | 7 px |
| 1300 px | none | none | none | 0 | 0 |

At 390 px all 7 names break in edit mode, and none without the sparkline. The same holds from 370 px; at 360 px
"Raspberry" still breaks.

## Goals / Non-Goals

**Goals:** the three defects are gone at every width where three columns are shown, and check names also at 390 px.

**Non-Goals:** phones narrower than 375 px; the table with the longest text from 801 to about 875 px, where two
columns are narrow (existing, needs an "expensive" cheapest hour); any change to the theme.

## Decisions

**Two columns up to 1279 px.** 1280 px is the first width at which even the longest table text stays inside the
panel, apart from its padding, with some room for a scrollbar. It is also a common window width, which keeps its
three columns. *Rejected:* 1250 px, where the longest text crosses the panel's edge; 1300 px, which needs no other rule
above 800 px but takes three columns away from 1280 px windows and does not help phones.

**No sparkline in edit mode.** One rule in `app.css`, next to `.check-name`:

```css
/* No room for it beside the edit controls. */
body:is(.editing, :has(#edit-toggle:checked)) .check .chart { display: none; }
```

The breakpoint alone does not fix the names at 1280 px or on phones. The sparkline takes 74 px and is not needed for
editing. The row keeps its height. The rule has no width limit: one behaviour is simpler, and 801 to 850 px needs it
as well. *Rejected:* the edit controls on a line of their own (rows move when edit mode starts) and hiding the
latency or uptime (less room gained).

**The scene keeps its focus.** The theme shows another part of the street above 1100 px
(`--nc-scene-focus: 440` instead of 255). With two columns at 1101, 1200, 1250 and 1279 px the panels cover most of
it, as at 1000 px, and the picture covers the whole window. Nothing to override.

**Widths in `check.py`.** `SIZES` gets 1279x1000 and 1280x1000 in place of 1101x1000: the widest two and the narrowest
three columns. 1000 px stays as a narrow two-column window. The run takes 35 s with an unchanged page, as before.

**`KNOWN` goes, with its code.** Nothing else uses it. `check` becomes:

```python
def check(name, width, view, script):
    global failed
    found = page.js(script)
    result = "FAIL" if found else "PASS"
    failed = failed or bool(found)
    print(f"{result} {width:4} {view:8} {name:8} {'; '.join(found)}".rstrip(), flush=True)
```

A later defect that must wait can bring the list back from the Git history.

## Risks / Trade-offs

- [Windows from 1101 to 1279 px show less without scrolling] → Accepted: three columns have no room there.
- [No check looks for broken words] → The images at 390 and 1280 px show them; an automatic check was not requested.
