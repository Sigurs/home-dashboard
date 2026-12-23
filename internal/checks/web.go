// Check management handlers (openspec change db-backed-checks): the edit-
// mode form CRUD and the reorder API for the checks table. Mirrors
// internal/todos exactly — same PRG + ?error= pattern, same local copies of
// the shared helpers (the packages deliberately don't share them) — plus
// the reload signal that tells the scheduler's reconciler the stored list
// changed.
package checks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/store"
)

// maxOrderBody caps a reorder request; the check list of a home dashboard
// is tiny, so 4 MB is already generous (same cap the other order endpoints
// use).
const maxOrderBody = 4 << 20

// Limits of the test route: it connects to whatever address the request
// names, so a test is short and only a few run at a time. maxTestTimeout is
// a variable so tests can shorten it.
const (
	maxTests      = 4
	maxTestDetail = 200 // characters
)

var maxTestTimeout = 10 * time.Second

// Register adds every check-management route to mux. Every route that
// changes data is wrapped in http.CrossOriginProtection (Go 1.25+ stdlib):
// it rejects requests whose Origin/Sec-Fetch-Site headers say they came
// from another site, with 403 — the CSRF defence for an unauthenticated LAN
// app (§6). reload is the scheduler's signal channel (buffered, capacity
// 1); every successful mutation sends on it so the running set converges
// without a restart. The test route changes nothing, but it makes the server
// connect to an address from the request, so it is wrapped too.
func Register(mux *http.ServeMux, pool *pgxpool.Pool, reload chan struct{}) {
	s := &server{pool: pool, cop: http.NewCrossOriginProtection(), reload: reload, tests: make(chan struct{}, maxTests)}

	mux.Handle("POST /checks", s.cop.Handler(http.HandlerFunc(s.create)))
	mux.Handle("POST /checks/{id}", s.cop.Handler(http.HandlerFunc(s.update)))
	mux.Handle("POST /checks/{id}/delete", s.cop.Handler(http.HandlerFunc(s.delete)))
	mux.Handle("POST /api/checks/order", s.cop.Handler(http.HandlerFunc(s.order)))
	mux.Handle("POST /api/checks/test", s.cop.Handler(http.HandlerFunc(s.test)))
}

type server struct {
	pool   *pgxpool.Pool
	cop    *http.CrossOriginProtection
	reload chan struct{}
	tests  chan struct{} // holds one value per running test
}

// signal wakes the reconciler after a successful write. Non-blocking: the
// channel is buffered with capacity 1, so bursts coalesce into one pending
// reconcile, and a full channel means one is already pending.
func (s *server) signal() {
	select {
	case s.reload <- struct{}{}:
	default:
	}
}

// --- form handlers ----------------------------------------------------------
//
// The pattern is POST-then-redirect (HTTP 303 See Other): after a POST the
// browser is told to GET "/" again, so refreshing the page never re-submits
// the form (same PRG pattern as internal/links and internal/todos).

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

// checkFromForm reads the edit/add form into a Check. The checkboxes post
// "on" when ticked and are absent otherwise (no JS needed); an empty
// expect_status field means 0 (unset) — the store applies the interval and
// timeout defaults.
func checkFromForm(r *http.Request) (store.Check, error) {
	c := store.Check{
		Name:          r.FormValue("name"),
		Type:          r.FormValue("type"),
		Target:        r.FormValue("target"),
		Group:         r.FormValue("group"),
		Interval:      r.FormValue("interval"),
		Timeout:       r.FormValue("timeout"),
		TLSSkipVerify: r.FormValue("tls_skip_verify") == "on",
		Private:       r.FormValue("private") == "on",
		SNMPEnabled:   r.FormValue("snmp_enabled") == "on",
		SNMPHost:      r.FormValue("snmp_host"),
	}
	if v := strings.TrimSpace(r.FormValue("expect_status")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return store.Check{}, fmt.Errorf("%w: expect_status must be a number, got %q", store.ErrInvalidEntry, v)
		}
		c.ExpectStatus = n
	}
	return c, nil
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	c, err := checkFromForm(r)
	if err != nil {
		formRedirect(w, r, err)
		return
	}
	_, err = store.CreateCheck(r.Context(), s.pool, c)
	if err == nil {
		s.signal()
	}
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
	c, err := checkFromForm(r)
	if err != nil {
		formRedirect(w, r, err)
		return
	}
	err = store.UpdateCheck(r.Context(), s.pool, id, c)
	if err == nil {
		s.signal()
	}
	formRedirect(w, r, err)
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := store.DeleteCheck(r.Context(), s.pool, id)
	if err == nil {
		s.signal()
	}
	formRedirect(w, r, err)
}

// --- reorder API -------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// order renumbers the checks' positions from the request's id order, in one
// transaction (the shared store.reorder machinery): {"ok":true} or a 400
// with the error, like the other order endpoints.
func (s *server) order(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxOrderBody)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON: " + err.Error()})
		return
	}
	if err := store.ReorderChecks(r.Context(), s.pool, req.IDs); err != nil {
		if errors.Is(err, store.ErrInvalidEntry) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			// Never show database internals (host names, SQL) to the client.
			slog.Error("checks reorder failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		}
		return
	}
	s.signal()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- test API ----------------------------------------------------------------

// test runs the check in the form once and answers with its state, latency
// and detail. It stores nothing, signals nothing and reads no SNMP metrics.
func (s *server) test(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad form"})
		return
	}
	c, err := checkFromForm(r)
	if err == nil {
		if strings.TrimSpace(c.Name) == "" {
			c.Name = "test" // a check can be tested before it has a name
		}
		c, err = store.PrepareCheck(c)
	}
	var timeout time.Duration
	if err == nil {
		timeout, err = time.ParseDuration(c.Timeout)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// The buffered channel counts the running tests: a send that would
	// block means all slots are taken.
	select {
	case s.tests <- struct{}{}:
		defer func() { <-s.tests }()
	default:
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many tests are running, try again in a moment"})
		return
	}

	// The context as well as the timeout: it also ends the test when the
	// client disconnects.
	ctx, cancel := context.WithTimeout(r.Context(), maxTestTimeout)
	defer cancel()
	res := run(ctx, c, min(timeout, maxTestTimeout))

	detail := res.detail
	if chars := []rune(detail); len(chars) > maxTestDetail {
		detail = string(chars[:maxTestDetail])
	}
	if !res.ok && timeout > maxTestTimeout {
		detail += fmt.Sprintf(" (tests stop after %v)", maxTestTimeout)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     classify(res.ok, res.latency, res.certExpiry, time.Now(), SlowThreshold),
		"latency_ms": res.latency.Milliseconds(),
		"detail":     detail,
	})
}
