package web

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewMux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	if rec := get(t, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestIndex(t *testing.T) {
	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `/static/app.css`) {
		t.Error("index page does not link /static/app.css")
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
