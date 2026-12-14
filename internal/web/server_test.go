package web

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// fakePinger stands in for *pgxpool.Pool so the health handler can be tested
// without a database.
type fakePinger struct{ err error }

func (f fakePinger) Ping(ctx context.Context) error { return f.err }

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewMux(fakePinger{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	if rec := get(t, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHealthzDatabaseDown(t *testing.T) {
	rec := httptest.NewRecorder()
	mux := NewMux(fakePinger{err: errors.New("connection refused")})
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /healthz = %d, want %d when the ping fails", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestLogging(t *testing.T) {
	var buf bytes.Buffer
	// Swap in a JSON handler writing to buf; restore the default afterwards.
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	handler := LogRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	line := buf.String()
	// Exactly one line per request: the JSON handler ends each record with "\n".
	if n := strings.Count(line, "\n"); n != 1 {
		t.Errorf("expected exactly 1 log line, got %d: %q", n, line)
	}
	for _, want := range []string{`"method":"GET"`, `"path":"/healthz"`, `"status":418`, `"duration_ms":`} {
		if !strings.Contains(line, want) {
			t.Errorf("log line %q does not contain %s", line, want)
		}
	}
}

func TestIndexMovedToLinks(t *testing.T) {
	// The index page now lives in internal/links (it needs database data);
	// web.NewMux must NOT serve it, so "/" 404s here.
	rec := get(t, "/")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET / = %d, want 404 from web.NewMux", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anything", nil))

	headers := rec.Header()
	if got := headers.Get("Content-Security-Policy"); got !=
		"default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'" {
		t.Errorf("CSP = %q", got)
	}
	if got := headers.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := headers.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
}

func TestTheme(t *testing.T) {
	rec := get(t, "/static/app.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/app.css = %d, want %d", rec.Code, http.StatusOK)
	}
	css := rec.Body.String()

	variables := []string{
		"--bg", "--bg-dark", "--bg-hl", "--border", "--fg", "--fg-dim",
		"--comment", "--blue", "--cyan", "--green", "--yellow", "--orange",
		"--red", "--magenta", "--teal",
	}
	for _, v := range variables {
		// The colon makes "--bg:" distinct from "--bg-dark:".
		if !strings.Contains(css, v+":") {
			t.Errorf("app.css does not define %s", v)
		}
	}

	// No colour literals outside the :root block.
	root := regexp.MustCompile(`(?s):root\s*\{.*?\}`)
	rest := root.ReplaceAllString(css, "")
	if m := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`).FindString(rest); m != "" {
		t.Errorf("colour literal %s outside :root", m)
	}
}
