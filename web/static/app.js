// app.js — progressive enhancement only (PLAN.md §6/§7). The page's forms
// work without this file; here we add search, edit mode, the icon badge,
// drag-and-drop, confirm dialogs and the §7 fragment refresh.
"use strict";

// --- confirm dialogs (delete, import) --------------------------------------
// Chosen pattern: one delegated listener on form[data-confirm], because
// inline onsubmit attributes are blocked by the CSP (script-src 'self').
document.addEventListener("submit", (ev) => {
  const form = ev.target.closest("form[data-confirm]");
  if (form && !window.confirm(form.dataset.confirm)) ev.preventDefault();
});

// --- icon fallback: coloured first-letter badge -----------------------------
// Capture phase: an <img> error does not bubble, so a bubble-phase listener
// would never see it. Inline onerror is blocked by the CSP.
const BADGE_COLORS = ["blue", "cyan", "green", "yellow", "orange", "red", "magenta", "teal"];
document.addEventListener("error", (ev) => {
  const img = ev.target;
  if (!(img instanceof HTMLImageElement) || !img.dataset.letter) return;
  const letter = img.dataset.letter.trim().charAt(0).toUpperCase() || "?";
  // Same letter always gets the same colour, so the badge is stable.
  const color = BADGE_COLORS[img.dataset.letter.codePointAt(0) % BADGE_COLORS.length];
  const badge = document.createElement("span");
  badge.className = "badge badge-" + color;
  badge.textContent = letter;
  badge.setAttribute("aria-hidden", "true");
  img.replaceWith(badge);
}, true);

// --- edit mode ---------------------------------------------------------------
// The checkbox itself drives CSS visibility (:has), so edit mode works
// without JS; the body class is for Sortable and styling hooks.
const editToggle = document.getElementById("edit-toggle");
const syncEditClass = () => document.body.classList.toggle("editing", editToggle.checked);
editToggle.addEventListener("change", syncEditClass);
syncEditClass();

// --- search -------------------------------------------------------------------
const searchInput = document.getElementById("search");
// The web-search fallback (the owner's SearXNG base URL) arrives via the
// template's data-websearch attribute; empty means "no web search".
const WEBSEARCH_BASE = searchInput.dataset.websearch || "";

function searchableItems() {
  return document.querySelectorAll("[data-search]");
}

function filterItems() {
  const q = searchInput.value.trim().toLowerCase();
  for (const item of searchableItems()) {
    // A group whose bookmarks are all filtered out hides too (checked below).
    item.hidden = q !== "" && !item.dataset.search.toLowerCase().includes(q);
  }
  for (const group of document.querySelectorAll(".group")) {
    const visible = group.querySelectorAll(".bookmark:not([hidden])").length;
    group.hidden = q !== "" && visible === 0 && group.dataset.search.toLowerCase().indexOf(q) === -1;
  }
}

searchInput.addEventListener("input", filterItems);
searchInput.addEventListener("keydown", (ev) => {
  if (ev.key !== "Enter") return;
  ev.preventDefault();
  const first = [...searchableItems()].find((el) => !el.hidden && el.querySelector("a[href]"));
  if (first) {
    window.location.href = first.querySelector("a[href]").href;
  } else if (searchInput.value.trim() !== "" && WEBSEARCH_BASE) {
    // No local match: query the configured SearXNG in a new tab; the
    // "noopener" feature string leaves the new tab no window.opener.
    const base = WEBSEARCH_BASE.replace(/\/+$/, ""); // tolerate a trailing slash
    window.open(base + "/search?q=" + encodeURIComponent(searchInput.value.trim()), "_blank", "noopener");
  }
});

// "/" focuses the search box from anywhere that is not already a text field.
document.addEventListener("keydown", (ev) => {
  if (ev.key !== "/" || ev.metaKey || ev.ctrlKey || ev.altKey) return;
  const tag = document.activeElement.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || document.activeElement.isContentEditable) return;
  ev.preventDefault();
  searchInput.focus();
});

// --- fragment refresh (§7) ------------------------------------------------------
// Every [data-refresh="N" data-fragment="name"] element re-fetches
// /fragment/<name> every N seconds and swaps its content. Recursive
// setTimeout per element (not setInterval): the next fetch is scheduled
// only after the previous one settled, so responses never pile up. The
// URL is a same-origin constant plus our own rendered attribute; a failed
// fetch keeps the old content until the next cycle.
for (const el of document.querySelectorAll("[data-refresh]")) {
  const poll = async () => {
    // Edit mode pauses the swap: a periodic refresh would clobber open
    // edit forms and popovers (the checks panel is editable in place).
    if (!document.body.classList.contains("editing")) {
      try {
        const res = await fetch("/fragment/" + el.dataset.fragment);
        if (res.ok) {
          el.innerHTML = await res.text();
          syncSecrets(el); // the swap recreates [data-reveal]; re-apply the state
          initCheckSortables(el); // the swap recreates ul.check-list; re-arm drag
        }
      } catch { /* offline or slow: keep the old content */ }
    }
    setTimeout(poll, Number(el.dataset.refresh) * 1000);
  };
  setTimeout(poll, Number(el.dataset.refresh) * 1000);
}

// --- secrets (public IP, wifi MACs): blurred until clicked -------------------
// The internet and wifi fragments are swapped periodically, which
// recreates the secret elements and loses any toggled class — so the
// revealed state lives in a Set keyed by the value (an IP or a MAC) and
// is re-applied after every swap. The text is in the HTML either way:
// this is a visual hide for shared screens, not a security boundary.
const revealedSecrets = new Set();

function syncSecrets(root) {
  for (const el of (root || document).querySelectorAll("[data-reveal]")) {
    const on = revealedSecrets.has(el.dataset.reveal);
    el.classList.toggle("revealed", on);
    el.setAttribute("aria-pressed", String(on));
  }
}

function toggleSecret(el) {
  const key = el.dataset.reveal;
  if (revealedSecrets.has(key)) revealedSecrets.delete(key);
  else revealedSecrets.add(key);
  syncSecrets();
}

document.addEventListener("click", (ev) => {
  const el = ev.target.closest("[data-reveal]");
  if (el) toggleSecret(el);
});

document.addEventListener("keydown", (ev) => {
  const el = ev.target.closest("[data-reveal]");
  if (!el || (ev.key !== "Enter" && ev.key !== " ")) return;
  ev.preventDefault();
  toggleSecret(el);
});

// --- chart tooltip (owner: the usual instant hover info on the electricity
// chart) ---------------------------------------------------------------------
// One fixed-position div in <body> — outside the 60 s fragment swap, which
// would destroy anything rendered inside the panel — fed by a delegated
// mousemove on [data-tip] elements. Native SVG <title> tooltips were the
// first attempt: they appear only after ~1 s and would double up.
const chartTip = document.createElement("div");
chartTip.className = "chart-tip";
chartTip.hidden = true;
document.body.append(chartTip);
document.addEventListener("mousemove", (ev) => {
  const el = ev.target.closest("[data-tip]");
  chartTip.hidden = !el;
  if (!el) return;
  chartTip.textContent = el.dataset.tip;
  // Clamp to the right viewport edge; pointer-events: none keeps the tip
  // from ever stealing the mousemove it is chasing.
  chartTip.style.left = Math.min(ev.clientX + 12, window.innerWidth - chartTip.offsetWidth - 8) + "px";
  chartTip.style.top = ev.clientY + 14 + "px";
});

// --- drag-and-drop reordering (SortableJS, vendored) ----------------------------
function postOrder(url, body) {
  // Same-origin fetch: the browser adds the Origin header, which
  // CrossOriginProtection on the server checks.
  const init = { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
  return fetch(url, init).then((res) => {
    if (!res.ok) window.location.reload(); // roll the UI back to server truth
    return res;
  });
}

function idsIn(list) {
  return [...list.querySelectorAll("[data-id]")].map((el) => Number(el.dataset.id));
}

function initCheckSortables(root) {
  // The checks fragment swap recreates ul.check-list, so this runs after
  // every swap too; the data-sortable flag keeps each list from getting a
  // second Sortable instance.
  for (const list of (root || document).querySelectorAll("ul.check-list:not([data-sortable])")) {
    list.dataset.sortable = "1";
    new Sortable(list, {
      handle: ".drag-handle", animation: 150,
      onEnd: () => postOrder("/api/checks/order", { ids: idsIn(list) }),
    });
  }
}

function initSortables() {
  const shortlinks = document.getElementById("shortlinks-list");
  const groupsGrid = document.getElementById("groups-grid");
  if (shortlinks) {
    new Sortable(shortlinks, {
      handle: ".drag-handle", animation: 150,
      onEnd: () => postOrder("/api/shortlinks/order", { ids: idsIn(shortlinks) }),
    });
  }
  if (groupsGrid) {
    new Sortable(groupsGrid, {
      handle: ".drag-handle", animation: 150,
      onEnd: () => postOrder("/api/groups/order", { ids: idsIn(groupsGrid) }),
    });
  }
  for (const list of document.querySelectorAll("ul.bookmarks")) {
    new Sortable(list, {
      group: "bookmarks", // shared group: bookmarks can move between columns
      handle: ".drag-handle", animation: 150,
      // onAdd fires when a bookmark arrives from another list; onEnd covers
      // reordering within one. Both persist the full new order of the list
      // the bookmark now lives in, with its group id.
      onAdd: (ev) => saveBookmarks(ev.to),
      onEnd: (ev) => { if (ev.from === ev.to) saveBookmarks(ev.to); },
    });
  }
  // The two todo lists reorder within themselves (owner request); no
  // shared group — a todo changes list only via the done toggle, never
  // by dragging.
  for (const list of document.querySelectorAll("ul.todos-list, ul.todos-completed")) {
    new Sortable(list, {
      handle: ".drag-handle", animation: 150,
      onEnd: () => postOrder("/api/todos/order", { ids: idsIn(list) }),
    });
  }
}

function saveBookmarks(list) {
  postOrder("/api/bookmarks/order", { ids: idsIn(list), group_id: Number(list.dataset.groupId) });
}

initSortables();
initCheckSortables();