// Package todos holds the HTTP handlers and panel data for the todos panel
// (owner request): form CRUD, the done toggle, the reorder API and the
// render-ready todo lists. The same pattern as internal/links — this
// package never imports it (internal/links imports this one for the index
// page), so the shared helpers are small local copies.
package todos

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// maxOrderBody caps a reorder request; the order of a home dashboard's
// todos is tiny, so 4 MB is already generous (same cap the links order
// endpoints use).
const maxOrderBody = 4 << 20

// Register adds every todo route to mux. Every route that changes data is
// wrapped in http.CrossOriginProtection (Go 1.25+ stdlib): it rejects
// requests whose Origin/Sec-Fetch-Site headers say they came from another
// site, with 403 — the CSRF defence for an unauthenticated LAN app (§6).
func Register(mux *http.ServeMux, pool *pgxpool.Pool) {
	s := &server{pool: pool, cop: http.NewCrossOriginProtection()}

	mux.Handle("POST /todos", s.cop.Handler(http.HandlerFunc(s.create)))
	mux.Handle("POST /todos/{id}", s.cop.Handler(http.HandlerFunc(s.update)))
	mux.Handle("POST /todos/{id}/delete", s.cop.Handler(http.HandlerFunc(s.delete)))
	// The done toggle carries the target state in a hidden form field, so
	// marking done/undone works without JavaScript and without a
	// read-modify-write race (§6).
	mux.Handle("POST /todos/{id}/done", s.cop.Handler(http.HandlerFunc(s.setDone)))
	mux.Handle("POST /api/todos/order", s.cop.Handler(http.HandlerFunc(s.order)))
}

type server struct {
	pool *pgxpool.Pool
	cop  *http.CrossOriginProtection
}

// --- form handlers ----------------------------------------------------------
//
// The pattern is POST-then-redirect (HTTP 303 See Other): after a POST the
// browser is told to GET "/" again, so refreshing the page never re-submits
// the form (same PRG pattern as internal/links).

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

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	_, err := store.CreateTodo(r.Context(), s.pool,
		r.FormValue("title"), r.FormValue("priority"), r.FormValue("due_date"))
	formRedirect(w, r, err)
}

func (s *server) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	err := store.UpdateTodo(r.Context(), s.pool, id,
		r.FormValue("title"), r.FormValue("priority"), r.FormValue("due_date"))
	formRedirect(w, r, err)
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	formRedirect(w, r, store.DeleteTodo(r.Context(), s.pool, id))
}

// setDone applies the explicit target done-state from the form's hidden
// "done" field (no blind flip: a double-clicked toggle cannot flip twice).
func (s *server) setDone(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	done, err := strconv.ParseBool(r.FormValue("done"))
	if err != nil {
		http.Error(w, "bad done state", http.StatusBadRequest)
		return
	}
	formRedirect(w, r, store.SetTodoDone(r.Context(), s.pool, id, done))
}

// --- reorder API -------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// order renumbers the todos' positions from the request's id order, in one
// transaction (the shared store.reorder machinery): {"ok":true} or a 400
// with the error, like the links order endpoints.
func (s *server) order(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxOrderBody)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON: " + err.Error()})
		return
	}
	if err := store.ReorderTodos(r.Context(), s.pool, req.IDs); err != nil {
		if errors.Is(err, store.ErrInvalidEntry) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			// Never show database internals (host names, SQL) to the client.
			slog.Error("todos reorder failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- panel data ----------------------------------------------------------------

// TodoView is a todo prepared for rendering: the stored row plus the
// precomputed urgency class for its due date.
type TodoView struct {
	store.Todo
	// Urgency is "red" (overdue or due today), "yellow" (due within the
	// next 3 days), "green" (further out) or "" (no due date, or done).
	// Computed server-side so the colour coding is testable and identical
	// in every render path.
	Urgency string
}

// Panel is the todos panel's render input: the two lists the template
// renders (the completed one hidden by default behind a disclosure), each
// in manual order.
type Panel struct {
	Active    []TodoView // not done
	Completed []TodoView // done
}

// PanelData loads the todos and splits them into the active and completed
// lists, each with its urgency class, against the current date in the
// configured timezone. A bad timezone only costs the right date, not the list:
// the server's own date is used then.
func PanelData(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) (Panel, error) {
	now := time.Now()
	if loc, err := time.LoadLocation(cfg.Timezone); err != nil {
		slog.Error("todos timezone", "timezone", cfg.Timezone, "err", err)
	} else {
		now = now.In(loc)
	}
	return panelData(ctx, pool, now)
}

// panelData is PanelData with an injectable clock so the urgency
// thresholds are testable with fixed dates.
func panelData(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Panel, error) {
	todos, err := store.ListTodos(ctx, pool)
	if err != nil {
		return Panel{}, err
	}
	// The calendar day of now at UTC midnight, matching how the stored
	// date values parse (time.Parse("2006-01-02") is UTC midnight).
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	soon := today.AddDate(0, 0, 4) // due ≤ today+3d is "yellow"

	var p Panel
	for _, td := range todos {
		v := TodoView{Todo: td}
		switch {
		case td.Done || td.DueDate == nil:
			// No urgency colouring when done or undated.
		case !td.DueDate.After(today):
			v.Urgency = "red" // overdue or due today
		case td.DueDate.Before(soon):
			v.Urgency = "yellow"
		default:
			v.Urgency = "green"
		}
		if td.Done {
			p.Completed = append(p.Completed, v)
		} else {
			p.Active = append(p.Active, v)
		}
	}
	return p, nil
}
