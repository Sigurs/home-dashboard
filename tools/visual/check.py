"""Screenshots and layout checks of the page, see `./build.sh visual`."""
import sys
import time

from cdp import Page

URL = "http://dashboard:8080/"
SIZES = ((390, 844), (1000, 1300), (1101, 1000), (1440, 1000))
# Defects that exist already: they do not fail the run, but their absence does.
KNOWN = {1101: "table.windows"}  # the "Cheapest" table is wider than its panel

# Each check is JavaScript that returns a list of the elements at fault.

# Innermost elements that end right of an area that scrolls sideways, named by
# their table or the nearest element with a class.
WIDTH = """(() => {
  const found = new Set();
  for (const box of [document.documentElement, document.querySelector('main')]) {
    if (box.scrollWidth <= box.clientWidth) continue;
    const right = box.getBoundingClientRect().left + box.clientWidth + 0.5;
    const wide = e => e.checkVisibility() && e.getBoundingClientRect().right > right;
    const inner = [...box.querySelectorAll('*')].filter(e => wide(e) && ![...e.children].some(wide));
    if (!inner.length) found.add(box.tagName);
    for (const e of inner) {
      const named = e.closest('table') || e.closest('[class]');
      found.add(named.tagName.toLowerCase() + '.' + named.className);
    }
  }
  return [...found];
})()"""

# Titles and notes whose texts overlap. Text, not element boxes: the padding of
# a note may touch a title.
TITLES = """(() => {
  const all = [...document.querySelectorAll('.nc-title, .stale-note')].map(e => {
    const range = document.createRange();
    range.selectNodeContents(e);
    return [e.innerText.replace(/\\s+/g, ' ').trim(), range.getBoundingClientRect()];
  });
  const found = [];
  all.forEach(([a, r], i) => all.slice(i + 1).forEach(([b, s]) => {
    if (r.left < s.right && s.left < r.right && r.top < s.bottom && s.top < r.bottom) found.push(a + ' x ' + b);
  }));
  return found;
})()"""

# Edit controls that are not on top at each of their corners.
CONTROLS = """(() => {
  const found = [];
  let seen = 0;
  for (const e of document.querySelectorAll('.nc-iconbtn, .drag-handle')) {
    if (!e.checkVisibility({visibilityProperty: true})) continue;
    seen++;
    e.scrollIntoView({block: 'nearest'});
    const r = e.getBoundingClientRect();
    const corners = [[r.left, r.top], [r.right - 1, r.top], [r.left, r.bottom - 1], [r.right - 1, r.bottom - 1]];
    if (!corners.every(([x, y]) => e.contains(document.elementFromPoint(x, y))))
      found.push((e.ariaLabel || e.className) + ' in ' + e.parentElement.closest('[class]').className);
  }
  document.querySelector('main').scrollTop = 0;
  scrollTo(0, 0);
  return seen ? found : ['no controls'];
})()"""

FORM = """(() => {
  const form = document.querySelector('.group details[open] form');
  if (!form) return ['no open form'];
  const r = form.getBoundingClientRect();
  return r.left < 0 || r.top < 0 || r.right > innerWidth || r.bottom > innerHeight ? ['form'] : [];
})()"""

# The router's rates need two polls, so they come last.
READY = """document.readyState == 'complete' && location.href != 'about:blank'
  && !!document.querySelector('.prs a') && !!document.querySelector('.windows')
  && /\\d\\s*Mbit/.test(document.querySelector('.router-internet').innerText)"""
OUTDATED = "document.querySelectorAll('.is-stale').length == document.querySelectorAll('[data-refresh]').length"

page = Page()
failed = False


def wait(expression, seconds, message):
    for _ in range(seconds * 10):
        if page.js(expression):
            return
        time.sleep(0.1)
    raise SystemExit(f"visual: {message} within {seconds} s")


def load():
    page("Page.navigate", url=URL)
    wait(READY, 20, "the page did not show all data")


def check(name, width, view, script):
    global failed
    found = page.js(script)
    result = "FAIL" if found else "PASS"
    known = KNOWN.get(width) if name == "width" else None
    if known and found == [known]:
        result = "KNOWN"
    elif known and known not in found:
        result = "FAIL"
        found.append(f"known defect is gone, remove it from KNOWN: {known}")
    failed = failed or result == "FAIL"
    print(f"{result:5} {width:4} {view:8} {name:8} {'; '.join(found)}".rstrip(), flush=True)


def shot(width, view):
    # On a phone the whole page scrolls, so show all of it, except for the form.
    page.shot(f"/out/{width}-{view}.png", full=width <= 800 and view != "form")


for width, height in SIZES:
    page.size(width, height)
    load()
    shot(width, "normal")
    check("width", width, "normal", WIDTH)
    check("titles", width, "normal", TITLES)

    page.js("document.querySelector('label[for=edit-toggle]').click()")
    time.sleep(0.3)  # CSS transitions
    shot(width, "edit")
    check("width", width, "edit", WIDTH)
    check("controls", width, "edit", CONTROLS)

    page.js("document.querySelector('.group details summary').click()")
    time.sleep(0.3)
    shot(width, "form")
    check("form", width, "form", FORM)

# Every refresh fails and 200 s pass at once: the notes appear after three missed
# refreshes, at most 180 s. The page's clock stands still afterwards.
load()
page("Network.enable")
page("Network.setBlockedURLs", urls=["*/fragment/*"])
page("Emulation.setVirtualTimePolicy", policy="advance", budget=200000)
wait(OUTDATED, 10, "not every live section was marked as outdated")
for width, height in SIZES:
    page.size(width, height)
    time.sleep(0.3)
    shot(width, "outdated")
    check("width", width, "outdated", WIDTH)
    check("titles", width, "outdated", TITLES)

sys.exit(failed)
