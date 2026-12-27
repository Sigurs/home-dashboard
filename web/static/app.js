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

// --- add and edit forms keep their input -------------------------------------
// The server answers a rejected change with a redirect to /?error=…, which
// would close the form and lose what was typed. So send the form with fetch
// and show the error inside it. A stored change reloads the page or the todo panel.
const KEEP_INPUT = "form.nc-form:not([data-confirm]), form.add-group, form.todo-add";
const alertPlace = (form) => form.matches(KEEP_INPUT) ? form : form.closest(".todo"); // toggle, delete: the row
document.addEventListener("submit", (ev) => {
  const form = ev.target;
  const isTodo = form.matches(".todos form");
  if (ev.defaultPrevented || !(isTodo || form.matches(KEEP_INPUT))) return;
  ev.preventDefault();
  if (form.dataset.sending || form.matches(".todo-done") && isSecondClick(form)) return; // one request at a time
  form.dataset.sending = "1";
  alertPlace(form).querySelector(":scope > .nc-alert")?.remove();
  const sent = checkFields(form);
  if (isTodo) queueTodo(() => sendForm(form, sent, true)); else sendForm(form, sent, false);
});

async function sendForm(form, sent, isTodo) {
  let message = "Could not confirm the change. Check the connection and whether it was saved.";
  try {
    // URLSearchParams: the handlers read url-encoded bodies, not multipart.
    const res = await fetch(form.action, { method: "POST", body: sent, signal: isTodo ? AbortSignal.timeout(10000) : null });
    const error = new URL(res.url).searchParams.get("error");
    if (!error && res.ok) {
      if (isTodo) return updateTodos(form, sent, await res.text());
      keepEditMode();
      return location.replace("/"); // not reload(): the address may be an old /?error=…
    }
    if (error) message = error;
  } catch { /* no usable answer: keep the message above */ }
  if (!form.isConnected) form = document.querySelector(`.todos form[action="${form.getAttribute("action")}"]`);
  if (!form) return; // an earlier answer replaced the row, and the todo is gone
  const alert = document.createElement("p");
  alert.className = "nc-alert";
  alert.setAttribute("role", "alert");
  alert.textContent = message; // as text: it can quote what was typed
  alertPlace(form).append(alert);
  alert.scrollIntoView({ block: "nearest" }); // a form can reach below the window
  delete form.dataset.sending;
}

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
// An icon that failed before the listener existed is loaded again, so that a
// second failure reaches it. Not replaced at once: a working SVG without a
// size can have the width 0 too.
for (const img of document.querySelectorAll("img[data-letter]")) {
  if (img.complete && img.naturalWidth === 0) img.src = img.src;
}

// --- edit mode ---------------------------------------------------------------
// The checkbox itself drives CSS visibility (:has), so edit mode works
// without JS; the body class is for Sortable and styling hooks.
const editToggle = document.getElementById("edit-toggle");
const syncEditClass = () => document.body.classList.toggle("editing", editToggle.checked);
editToggle.addEventListener("change", syncEditClass);
syncEditClass();

// A change stored outside the todo panel loads the page again. This makes that
// one load start in edit mode; the flag is read near the end of this file. The listener is for the
// forms the browser submits: it runs after the two above, so a declined
// prompt or a form sent with fetch is already prevented here.
function keepEditMode() {
  try {
    if (editToggle.checked) sessionStorage.setItem("keep-edit", "1");
  } catch { /* site data blocked: edit mode is off after the load */ }
}
document.addEventListener("submit", (ev) => {
  if (!ev.defaultPrevented) keepEditMode();
});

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
  // The filter hides every bookmark of a group that matches by name only: then take its first one.
  const links = [...document.querySelectorAll("[data-search]:not([hidden]) a[href]")];
  const first = links.find((a) => !a.closest("[hidden]")) || links[0];
  if (first) {
    window.open(first.href, "_blank", "noopener");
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
// fetch keeps the old content until the next cycle. After three intervals,
// and at least a minute, without a success the section says how old it is
// and app.css takes its colours away.
for (const el of document.querySelectorAll("[data-refresh]")) {
  const interval = Number(el.dataset.refresh) * 1000;
  const note = document.createElement("p");
  note.className = "stale-note";
  let lastOk = Date.now();
  const update = async () => {
    try {
      // The timeout also covers reading the body of a server that hangs.
      const res = await fetch("/fragment/" + el.dataset.fragment, { signal: AbortSignal.timeout(10000) });
      if (!res.ok) throw new Error("status " + res.status);
      el.innerHTML = await res.text(); // also removes the note
      el.classList.remove("is-stale");
      lastOk = Date.now();
      syncSecrets(el); // the swap recreates [data-reveal]; re-apply the state
      initCheckSortables(el); // the swap recreates ul.check-list; re-arm drag
    } catch { // offline, slow or an error status: keep the old content
      const age = Date.now() - lastOk;
      if (age >= Math.max(3 * interval, 60000)) {
        note.textContent = `last updated ${Math.floor(age / 60000)} min ago`;
        el.append(note);
        el.classList.add("is-stale");
      }
    }
  };
  const poll = async () => {
    // Edit mode pauses the swap: a periodic refresh would clobber open
    // edit forms and popovers (the checks panel is editable in place).
    if (!document.body.classList.contains("editing")) await update();
    setTimeout(poll, interval);
  };
  setTimeout(poll, interval);

  // A form named <fragment>-refresh makes the server fetch new data first. It
  // answers when it has them. Edit mode does not matter: only the pull
  // requests have this form, and they have nothing to edit.
  const form = document.getElementById(el.dataset.fragment + "-refresh");
  form?.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const button = form.elements[0];
    if (button.ariaBusy) return; // not disabled: that would drop the focus
    button.ariaBusy = "true";
    try {
      const res = await fetch(form.action, { method: "POST", signal: AbortSignal.timeout(65000) });
      if (!res.ok) throw new Error("status " + res.status);
      await update();
    } catch {
      note.textContent = "could not refresh";
      el.append(note);
    }
    button.ariaBusy = null;
  });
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
  const init = { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    signal: AbortSignal.timeout(10000) }; // a todo request can be waiting for this one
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
}

// The two todo lists reorder within themselves (owner request); no
// shared group — a todo changes list only via the done toggle, never
// by dragging. Runs again after every update of the panel.
let orderStored = Promise.resolve();
function initTodoSortables() {
  for (const list of document.querySelectorAll("ul.todos-list, ul.todos-completed")) {
    new Sortable(list, {
      handle: ".drag-handle", animation: 150,
      onEnd: () => {
        [...list.children].forEach((row, i) => { row.dataset.position = i; }); // as the server will
        orderStored = postOrder("/api/todos/order", { ids: idsIn(list) }).catch(() => {});
      },
    });
  }
}

function saveBookmarks(list) {
  postOrder("/api/bookmarks/order", { ids: idsIn(list), group_id: Number(list.dataset.groupId) });
}

initSortables();
initTodoSortables();
initCheckSortables();

// --- test a check before saving it ---------------------------------------------
const checkFields = (form) => new URLSearchParams(new FormData(form));
document.addEventListener("click", async (ev) => {
  const form = ev.target.closest(".check-test")?.form;
  if (!form || form.dataset.testing) return; // one test per form at a time
  form.dataset.testing = "1";
  const result = form.querySelector(".check-result");
  const sent = checkFields(form);
  result.textContent = "testing…";
  let text = "The test could not be run. Check the connection to the dashboard.";
  try {
    const res = await fetch("/api/checks/test", { method: "POST", body: sent, signal: AbortSignal.timeout(30000) });
    const answer = await res.json();
    if (answer.error) text = answer.error;
    else if (res.ok) text = `${answer.status} · ${answer.latency_ms} ms · ${answer.detail}`;
  } catch { /* no usable answer: keep the message above */ }
  delete form.dataset.testing;
  // An answer for values that are no longer in the form would mislead.
  if (String(checkFields(form)) !== String(sent)) return;
  result.textContent = text;
  result.scrollIntoView({ block: "nearest" }); // a form can reach below the window
});
document.addEventListener("input", (ev) => {
  const result = ev.target.form?.querySelector(".check-result");
  if (result) result.textContent = "";
});

// --- edit mode after a change: one page load only ------------------------------
try {
  if (sessionStorage.getItem("keep-edit")) {
    sessionStorage.removeItem("keep-edit");
    editToggle.checked = true;
    syncEditClass();
  }
} catch { /* site data blocked */ }

// --- todo panel: updated in place after a change --------------------------------
// One request at a time, each sent when the answer before it is in place, so
// every answer contains all earlier changes and none shows an older state.
let todoQueue = Promise.resolve();
function queueTodo(send) {
  document.body.dataset.busy = "1"; // app.css: no drag can start
  const turn = todoQueue = todoQueue.then(async () => {
    while (document.querySelector(".sortable-chosen")) await new Promise((done) => setTimeout(done, 200));
    await orderStored;
    await send();
    if (turn === todoQueue) delete document.body.dataset.busy;
  });
}

// The answer comes so fast that the second click of a double click would hit
// the control that is now in the same place, which can be the undo control.
let toggleTop = 0, toggleGuard = 0; // where the last toggle was, and until when
function isSecondClick(form) {
  const before = toggleTop;
  toggleTop = form.getBoundingClientRect().top;
  return Date.now() < toggleGuard && Math.abs(toggleTop - before) < 20; // less than a row
}

function updateTodos(form, sent, html) { // html: the index page after the change
  const panel = document.querySelector("section.todos");
  const fresh = document.adoptNode(new DOMParser().parseFromString(html, "text/html").querySelector("section.todos"));
  const focused = document.activeElement;
  const byKeyboard = panel.contains(focused) && focused.matches(":focus-visible");
  const focusedForm = focused.closest(".item-edit")?.querySelector("form") || focused.form;
  const unchanged = String(checkFields(form)) === String(sent); // false: the user has typed on
  const added = form.matches(".todo-add") && unchanged;
  delete form.dataset.sending;
  if (form.matches(".todo-done")) {
    if (sent.get("done") === "true") undoUntil[form.closest(".todo").dataset.id] = Date.now() + 60000;
    toggleGuard = Date.now() + 500;
  }
  // What the user may be working on moves into the new content, except the edit just saved.
  const kept = [...panel.querySelectorAll(".todo-add, #show-completed, .item-edit[open]")]
    .filter((el) => added || !unchanged || !el.contains(form));
  for (const list of panel.querySelectorAll("ul")) Sortable.get(list)?.destroy();
  panel.replaceChildren(...fresh.childNodes);
  for (const el of kept) {
    const id = el.closest(".todo")?.dataset.id;
    panel.querySelector(id ? `[data-id="${id}"] .item-edit` : el.id ? "#" + el.id : ".todo-add")?.replaceWith(el);
  }
  placeUndoRows();
  initTodoSortables();
  document.querySelector("body > .nc-alert")?.remove(); // the error of an old /?error=…
  history.replaceState(null, "", "/");
  const title = panel.querySelector(".todo-add input");
  const same = panel.querySelector(`form[action="${focusedForm?.getAttribute("action")}"]`);
  let next = null; // after a mouse click: focus in the row would hold its undo window open
  if (added) form.reset();
  if (added && (focused === document.body || form.contains(focused))) next = title;
  else if (panel.contains(focused)) next = focused; // it was moved, which drops the focus
  else if (byKeyboard) next = same?.closest(".item-edit")?.querySelector("summary") || same?.querySelector("button") || title;
  next?.focus({ preventScroll: true });
}

// --- undo window: a todo marked done stays in the list for a minute -----------
// It is already stored as done. sessionStorage keeps the window across page loads.
const undoUntil = {}; // todo id: end time in ms
try { Object.assign(undoUntil, JSON.parse(sessionStorage.getItem("undoUntil"))); } catch { /* site data blocked */ }

function placeTodo(list, row) {
  // The server's order: by position, then by id.
  const after = (el) => el.dataset.position - row.dataset.position || el.dataset.id - row.dataset.id;
  list.insertBefore(row, [...list.children].find((el) => after(el) > 0) || null);
}

function endUndo(row) {
  const busy = () => row.matches(":hover, :focus-within") || row.querySelector(".item-edit[open]") ||
    document.querySelector(".todo.sortable-chosen");
  row.classList.toggle("leaving", !busy()); // app.css fades it over a second
  setTimeout(() => {
    if (!row.isConnected) return; // replaced by an update, which started a new timer
    if (!row.matches(".leaving") || busy()) return endUndo(row);
    row.classList.remove("leaving");
    placeTodo(document.querySelector(".todos-completed"), row);
    delete undoUntil[row.dataset.id];
  }, 1000);
}

// Puts the rows in their undo window back into the active list. An entry past
// its end belongs to a row that is still held there or fading.
function placeUndoRows() {
  for (const [id, until] of Object.entries(undoUntil)) {
    const row = document.querySelector(`.todos-completed [data-id="${id}"]`);
    if (!row) { delete undoUntil[id]; continue; }
    placeTodo(document.querySelector(".todos-list"), row);
    setTimeout(endUndo, until - Date.now(), row);
  }
  try { sessionStorage.setItem("undoUntil", JSON.stringify(undoUntil)); } catch { /* site data blocked */ }
}

for (const id in undoUntil) if (undoUntil[id] <= Date.now()) delete undoUntil[id];
placeUndoRows();
