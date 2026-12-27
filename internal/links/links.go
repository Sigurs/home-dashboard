// Package links holds the HTTP handlers and logic for short links and
// bookmark groups (PLAN.md §6): form CRUD, the reorder/export/import API
// and the rendered index page.
package links

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/electricity"
	"github.com/sigurs/home-dashboard/internal/github"
	"github.com/sigurs/home-dashboard/internal/icons"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/todos"
	"github.com/sigurs/home-dashboard/web"
)

// maxImportBody caps an import request; the export of a home dashboard is
// tiny, so 4 MB is already generous.
const maxImportBody = 4 << 20

// indexTmpl holds the page shell AND every section partial (the same set the
// fragments render from); parsed once, template.Must panics on a broken
// template, which is what we want for templates that are part of the code.
var indexTmpl = template.Must(
	template.New("index.html").ParseFS(web.FS, "templates/*.html"))

// fragmentNames is the fixed whitelist of the §7 live sections: the
// /fragment/{name} handler renders exactly these named templates, and
// anything else is a 404 — no arbitrary template lookup from the URL.
var fragmentNames = map[string]bool{
	"checks": true, "electricity": true,
	"internet": true, "wifi": true, "devices": true,
	"prs": true,
}

// groupData is a bookmark group with its bookmarks nested for the template.
type groupData struct {
	store.BookmarkGroup
	Bookmarks []store.Bookmark
}

// pageData is the index template's input.
type pageData struct {
	Error        string
	ShortLinks   []store.ShortLink
	Groups       []groupData
	Todos        todos.Panel
	Checks       []checks.CheckGroup
	ChecksUp     int
	ChecksTotal  int
	Electricity  *electricity.Panel
	Mikrotik     *mikrotik.Panel
	PRs          github.Panel
	WebSearchURL string // the search box's web-search fallback; empty = none
	Icons        map[string]store.LinkIcon
}

// IconSrc returns where the browser loads a link's icon from: the stored
// copy, or the icon's own address when there is none.
func (d pageData) IconSrc(iconURL, linkURL string) string {
	source := icons.FaviconURL(iconURL, linkURL)
	if icon, ok := d.Icons[source]; ok {
		return "/icons/" + icon.Hash
	}
	return source
}

// Register adds every link route to mux. Every route that changes data is
// wrapped in http.CrossOriginProtection (Go 1.25+ stdlib): it rejects
// requests whose Origin/Sec-Fetch-Site headers say they came from another
// site, with 403 — the CSRF defence for an unauthenticated LAN app (§6).
// cfg is the whole configuration: the index renders the status checks and
// the electricity panel from it. The poller feeds the three router panels
// (nil = the poller never started; the panels then show no data yet), prs the
// pull request panel. refreshIcons (buffered, capacity 1) tells internal/icons
// that a link was stored.
func Register(mux *http.ServeMux, pool *pgxpool.Pool, cfg *config.Config, poller *mikrotik.Poller, prs *github.Poller, refreshIcons chan struct{}) {
	s := &server{pool: pool, cop: http.NewCrossOriginProtection(), cfg: cfg, poller: poller, prs: prs, refreshIcons: refreshIcons}

	mux.HandleFunc("GET /{$}", s.index)
	// Fragment refresh (§7): each live section, standalone. A read-only
	// same-origin GET, so CrossOriginProtection does not wrap it.
	mux.HandleFunc("GET /fragment/{name}", s.fragment)

	mux.Handle("POST /shortlinks", s.cop.Handler(http.HandlerFunc(s.createShortLink)))
	mux.Handle("POST /shortlinks/{id}", s.cop.Handler(http.HandlerFunc(s.updateShortLink)))
	mux.Handle("POST /shortlinks/{id}/delete", s.cop.Handler(http.HandlerFunc(s.deleteShortLink)))

	mux.Handle("POST /groups", s.cop.Handler(http.HandlerFunc(s.createGroup)))
	mux.Handle("POST /groups/{id}", s.cop.Handler(http.HandlerFunc(s.updateGroup)))
	mux.Handle("POST /groups/{id}/delete", s.cop.Handler(http.HandlerFunc(s.deleteGroup)))

	mux.Handle("POST /bookmarks", s.cop.Handler(http.HandlerFunc(s.createBookmark)))
	mux.Handle("POST /bookmarks/{id}", s.cop.Handler(http.HandlerFunc(s.updateBookmark)))
	mux.Handle("POST /bookmarks/{id}/delete", s.cop.Handler(http.HandlerFunc(s.deleteBookmark)))

	mux.Handle("POST /api/shortlinks/order", s.cop.Handler(http.HandlerFunc(s.orderShortLinks)))
	mux.Handle("POST /api/groups/order", s.cop.Handler(http.HandlerFunc(s.orderGroups)))
	mux.Handle("POST /api/bookmarks/order", s.cop.Handler(http.HandlerFunc(s.orderBookmarks)))
	mux.HandleFunc("GET /api/export", s.exportJSON)
	mux.Handle("POST /api/import", s.cop.Handler(http.HandlerFunc(s.importJSON)))

	// The device acknowledge button is a plain form POST (no JS, §6):
	// PRG — 303 back to the index so the acknowledged device drops out
	// of the new-devices list on reload.
	mux.Handle("POST /api/devices/{mac}/ack", s.cop.Handler(http.HandlerFunc(s.ackDevice)))

	mux.Handle("POST /prs/refresh", s.cop.Handler(http.HandlerFunc(s.refreshPRs)))
}

type server struct {
	pool   *pgxpool.Pool
	cop    *http.CrossOriginProtection
	cfg    *config.Config
	poller *mikrotik.Poller
	prs    *github.Poller

	refreshIcons chan struct{}
}

// linkStored wakes the icon fetcher after a link was stored without an error.
// Non-blocking: a full channel means that a run is already pending.
func (s *server) linkStored(err error) {
	if err != nil {
		return
	}
	select {
	case s.refreshIcons <- struct{}{}:
	default:
	}
}

// --- index page and fragments ------------------------------------------------

// index renders the whole page; fragment renders one live section from the
// same template partial (PLAN.md §7). Both build their input the same way,
// so a fragment's HTML is exactly the section's inline HTML.
func (s *server) index(w http.ResponseWriter, r *http.Request) {
	data, err := s.pageData(r)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTmpl.ExecuteTemplate(w, "page", data); err != nil {
		// A partially written page cannot be recovered; log it and move on.
		slog.Error("index template", "err", err)
	}
}

// fragment serves one live section standalone. The name is checked against
// the fixed whitelist first: the URL never reaches the template engine.
func (s *server) fragment(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !fragmentNames[name] {
		http.NotFound(w, r)
		return
	}
	data, err := s.pageData(r)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTmpl.ExecuteTemplate(w, name, data); err != nil {
		slog.Error("fragment template", "fragment", name, "err", err)
	}
}

// pageData builds the shared template input. A database failure for the
// short links or the groups fails the request; the panels degrade
// individually instead (logged, degraded panel — see below).
func (s *server) pageData(r *http.Request) (pageData, error) {
	var data pageData
	links, err := store.ListShortLinks(r.Context(), s.pool)
	if err != nil {
		return data, err
	}
	groups, err := store.ListBookmarkGroups(r.Context(), s.pool)
	if err != nil {
		return data, err
	}
	bookmarks, err := store.ListBookmarks(r.Context(), s.pool)
	if err != nil {
		return data, err
	}

	// The checks panel degrades instead of failing the page: a broken query
	// is logged and the panel renders the configured checks as unknown
	// dots, while the rest of the page keeps working (§6).
	checkGroups, err := checks.PanelData(r.Context(), s.pool)
	if err != nil {
		slog.Error("checks panel", "err", err)
		checkGroups = checks.UnknownPanel(s.cfg.Checks)
	}

	// The electricity panel degrades the same way: a failed query is
	// logged and the section renders a degradation message, never the
	// error internals (§6).
	elecPanel, err := electricity.PanelData(r.Context(), s.pool, s.cfg)
	if err != nil {
		slog.Error("electricity panel", "err", err)
		elecPanel = nil
	}

	// The router panels degrade the same way — plus the poller's own
	// "router unreachable" state, which PanelData renders from memory
	// instead of failing (§6).
	var mikrotikPanel *mikrotik.Panel
	if s.poller != nil {
		mikrotikPanel, err = mikrotik.PanelData(r.Context(), s.pool, s.poller)
		if err != nil {
			slog.Error("mikrotik panel", "err", err)
			mikrotikPanel = nil
		}
	}

	// The todos panel degrades the same way: a failed query is logged and
	// the panel renders its empty state, never failing the page.
	todoPanel, err := todos.PanelData(r.Context(), s.pool, s.cfg)
	if err != nil {
		slog.Error("todos panel", "err", err)
		todoPanel = todos.Panel{}
	}

	// Without the stored icons the page uses the icons' own addresses.
	linkIcons, err := store.ListLinkIcons(r.Context(), s.pool)
	if err != nil {
		slog.Error("link icons", "err", err)
	}

	checksUp, checksTotal := countChecks(checkGroups)
	data = pageData{Error: r.URL.Query().Get("error"), ShortLinks: links,
		Checks: checkGroups, ChecksUp: checksUp, ChecksTotal: checksTotal,
		Electricity: elecPanel, Mikrotik: mikrotikPanel,
		PRs:          s.prs.PanelData(),
		Todos:        todoPanel,
		WebSearchURL: s.cfg.WebSearchURL,
		Icons:        linkIcons}
	for _, g := range groups {
		gd := groupData{BookmarkGroup: g}
		for _, b := range bookmarks {
			if b.GroupID == g.ID {
				gd.Bookmarks = append(gd.Bookmarks, b)
			}
		}
		data.Groups = append(data.Groups, gd)
	}
	return data, nil
}

// countChecks returns how many checks are up and how many there are. Every
// check that is not down counts as up, an unknown one (a fresh start) included.
func countChecks(groups []checks.CheckGroup) (up, total int) {
	for _, g := range groups {
		for _, c := range g.Checks {
			total++
			if c.Status != checks.StatusDown {
				up++
			}
		}
	}
	return up, total
}

// --- form handlers ----------------------------------------------------------
//
// The pattern is POST-then-redirect (HTTP 303 See Other): after a POST the
// browser is told to GET "/" again, so refreshing the page never re-submits
// the form. Python's Flask calls this the same PRG pattern.

// formRedirect sends the browser back to the index, carrying an error
// message in the query when the change failed (§6 wants clear errors).
// Only validation errors (ErrInvalidEntry) are shown: other errors may
// contain database internals (host names, SQL), so they are logged and
// replaced by a generic message.
func formRedirect(w http.ResponseWriter, r *http.Request, err error) {
	target := "/"
	if err != nil {
		msg := err.Error()
		if !errors.Is(err, store.ErrInvalidEntry) {
			slog.Error("form change failed", "err", err)
			msg = "database error"
		}
		target += "?error=" + url.QueryEscape(msg)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// pathID reads the {id} path value; a non-numeric id is a 400.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func (s *server) createShortLink(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	_, err := store.CreateShortLink(r.Context(), s.pool,
		r.FormValue("title"), r.FormValue("url"), r.FormValue("icon_url"))
	s.linkStored(err)
	formRedirect(w, r, err)
}

func (s *server) updateShortLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	err := store.UpdateShortLink(r.Context(), s.pool, id,
		r.FormValue("title"), r.FormValue("url"), r.FormValue("icon_url"))
	s.linkStored(err)
	formRedirect(w, r, err)
}

func (s *server) deleteShortLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	formRedirect(w, r, store.DeleteShortLink(r.Context(), s.pool, id))
}

func (s *server) createGroup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	_, err := store.CreateBookmarkGroup(r.Context(), s.pool, r.FormValue("name"))
	formRedirect(w, r, err)
}

func (s *server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	formRedirect(w, r, store.UpdateBookmarkGroup(r.Context(), s.pool, id, r.FormValue("name")))
}

func (s *server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	formRedirect(w, r, store.DeleteBookmarkGroup(r.Context(), s.pool, id))
}

func (s *server) createBookmark(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	groupID, err := strconv.ParseInt(r.FormValue("group_id"), 10, 64)
	if err != nil {
		formRedirect(w, r, fmt.Errorf("%w: bookmark needs a group", store.ErrInvalidEntry))
		return
	}
	_, err = store.CreateBookmark(r.Context(), s.pool, groupID,
		r.FormValue("title"), r.FormValue("url"),
		r.FormValue("description"), r.FormValue("icon_url"))
	s.linkStored(err)
	formRedirect(w, r, err)
}

func (s *server) updateBookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	err := store.UpdateBookmark(r.Context(), s.pool, id,
		r.FormValue("title"), r.FormValue("url"),
		r.FormValue("description"), r.FormValue("icon_url"))
	s.linkStored(err)
	formRedirect(w, r, err)
}

func (s *server) deleteBookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	formRedirect(w, r, store.DeleteBookmark(r.Context(), s.pool, id))
}

// --- device acknowledge -----------------------------------------------------

// ackDevice acknowledges one device (PLAN.md §6): validate the MAC from the
// path (400 on a bad format — the route is public, so the format check keeps
// garbage out of the query), answer an unknown MAC with 404, and on success
// PRG-redirect back to the index so the device leaves the new list. The form
// in the template is plain HTML; CrossOriginProtection wraps this route.
func (s *server) ackDevice(w http.ResponseWriter, r *http.Request) {
	mac := mikrotik.NormalizeMAC(r.PathValue("mac"))
	if !mikrotik.ValidMAC(mac) {
		http.Error(w, "bad mac", http.StatusBadRequest)
		return
	}
	ok, err := store.AckDevice(r.Context(), s.pool, mac)
	if err != nil {
		slog.Error("ack device", "err", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// --- pull requests ----------------------------------------------------------

// refreshPRs asks GitHub now and redirects to the index when the poll has
// ended. It takes no input; github.Poller limits how often GitHub is asked. A
// failed poll is shown in the panel, not here.
func (s *server) refreshPRs(w http.ResponseWriter, r *http.Request) {
	s.prs.Refresh(r.Context())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// --- JSON API ---------------------------------------------------------------

// orderRequest is the body of the reorder endpoints: the new id order and,
// for bookmarks, the group to move them into (0 = keep current group).
type orderRequest struct {
	IDs     []int64 `json:"ids"`
	GroupID int64   `json:"group_id"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *server) orderShortLinks(w http.ResponseWriter, r *http.Request) {
	s.reorder(w, r, func(ids []int64, groupID int64) error {
		return store.ReorderShortLinks(r.Context(), s.pool, ids)
	})
}

func (s *server) orderGroups(w http.ResponseWriter, r *http.Request) {
	s.reorder(w, r, func(ids []int64, groupID int64) error {
		return store.ReorderGroups(r.Context(), s.pool, ids)
	})
}

func (s *server) orderBookmarks(w http.ResponseWriter, r *http.Request) {
	s.reorder(w, r, func(ids []int64, groupID int64) error {
		return store.ReorderBookmarks(r.Context(), s.pool, ids, groupID)
	})
}

// reorder is the shared plumbing for the three order endpoints: decode the
// body, call the store function, answer {"ok":true} or a 400 with the error.
func (s *server) reorder(w http.ResponseWriter, r *http.Request, fn func(ids []int64, groupID int64) error) {
	var req orderRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxImportBody)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON: " + err.Error()})
		return
	}
	if err := fn(req.IDs, req.GroupID); err != nil {
		if errors.Is(err, store.ErrInvalidEntry) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			// Never show database internals (host names, SQL) to the client.
			slog.Error("reorder failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) exportJSON(w http.ResponseWriter, r *http.Request) {
	data, err := store.Export(r.Context(), s.pool)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// importJSON replaces everything (§6). It accepts either a raw JSON body
// (API callers, curl) or a form field "json" (the no-JS textarea form); a
// form submission is answered with a redirect, an API call with JSON.
func (s *server) importJSON(w http.ResponseWriter, r *http.Request) {
	fromForm := r.Header.Get("Content-Type") == "application/x-www-form-urlencoded"
	var body []byte
	var err error
	if fromForm {
		// Cap the form body too, so the no-JS textarea path has the same
		// limit as the raw-JSON path.
		r.Body = http.MaxBytesReader(w, r.Body, maxImportBody)
		if err = r.ParseForm(); err == nil {
			body = []byte(r.FormValue("json"))
		}
	} else {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxImportBody))
	}
	if err == nil {
		err = s.doImport(r, body)
		s.linkStored(err)
	}

	switch {
	case fromForm:
		// The browser form gets the PRG redirect like every other form.
		formRedirect(w, r, err)
	case err != nil:
		writeJSON(w, statusFor(err), map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (s *server) doImport(r *http.Request, body []byte) error {
	data, err := store.DecodeExport(body)
	if err != nil {
		return err
	}
	return store.Import(r.Context(), s.pool, data)
}

// statusFor maps a store error to a status: validation problems are the
// client's fault (400), anything else is a server error (500).
func statusFor(err error) int {
	if errors.Is(err, store.ErrInvalidEntry) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
