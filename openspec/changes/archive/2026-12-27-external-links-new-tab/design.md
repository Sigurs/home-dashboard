# Design

## Context

Only four links in the templates lead to other sites. License texts on the about page are escaped plain text without links.

## Goals / Non-Goals

**Goals:** a new tab for every external link, without JavaScript where it is a plain link; Enter opens the first visible match.

**Non-Goals:** a setting; changes to headers, edit mode or what the filter shows.

## Decisions

- **`target="_blank" rel="noopener"` on the four links.** `<base target="_blank">` would also send forms and internal links to new tabs, and each of those would need an exception. A click handler would need JavaScript.
- **Search: `window.open(href, "_blank", "noopener")`**, the same call as the web-search fallback a few lines below. It runs directly in the keydown handler, so it counts as a user action for popup blockers. With `noopener` the call returns `null` even on success, so the result is not checked.
- **Enter picks a link, not an entry.** Today it takes the first visible `[data-search]` element, which can be a group, and then that group's first link, even a hidden one. When only a group's name matches, `filterItems` shows the group but hides all its bookmarks, so skipping hidden links alone would open nothing. Hence:

  ```js
  const links = [...document.querySelectorAll("[data-search]:not([hidden]) a[href]")];
  const first = links.find((a) => !a.closest("[hidden]")) || links[0];
  ```

  `links` holds the links of all visible entries and groups in page order. The first one that is not hidden wins; if all are hidden, only group names matched and `links[0]` is the first bookmark of the first such group. A visible match therefore also wins over an earlier group that matches by name only. Showing all bookmarks of a group matched by name was rejected: it changes the filter.
- **Search text stays**, as with the fallback. Nothing clears it today; it only disappeared because the page was left.
- **No `noreferrer`.** `Referrer-Policy: same-origin` already keeps the dashboard's address from other sites, also in new tabs.
- **No icon or screen reader hint.** All links in these lists behave the same, and a hint would be read out on every one.

The attributes do not affect the `.chip > a::after` overlay, which belongs to the link, or edit mode, where the overlay ignores the pointer.

## Risks / Trade-offs

- [A link added later lacks the attributes] → The tests cover the existing links only; accepted for four links.
