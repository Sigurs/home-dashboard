package about

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// getAbout sends GET /about through a mux wired like main.go wires it.
// The page needs no database, so these tests run under any `go test`.
func getAbout(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/about", nil))
	return rec
}

func TestAboutPage(t *testing.T) {
	Version = "9.9.9"
	defer func() { Version = "" }()
	rec := getAbout(t)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /about = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Home dashboard", "9.9.9"} {
		if !strings.Contains(body, want) {
			t.Errorf("about page does not contain %q", want)
		}
	}
}

func TestDisplayVersion(t *testing.T) {
	Version = ""
	if got := displayVersion(); got != "dev" {
		t.Errorf("displayVersion() = %q, want dev", got)
	}
	Version = "0.1.0"
	if got := displayVersion(); got != "0.1.0" {
		t.Errorf("displayVersion() = %q, want 0.1.0", got)
	}
	Version = ""
}

// renderAbout runs the template directly so the degradation branches can
// be tested without touching the embedded licenses.json.
func renderAbout(t *testing.T, data pageData) string {
	t.Helper()
	var buf bytes.Buffer
	if err := aboutTmpl.ExecuteTemplate(&buf, "about", data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestAboutTemplateDegradesWithoutLicenses(t *testing.T) {
	// Version empty → displayVersion's "dev"; no licenses → the page
	// still renders, with the unavailable message (PLAN.md §9).
	Version = ""
	body := renderAbout(t, pageData{Version: displayVersion()})
	for _, want := range []string{"dev", "licenses unavailable"} {
		if !strings.Contains(body, want) {
			t.Errorf("degraded about page does not contain %q", want)
		}
	}
}

func TestAboutEscapesLicenseText(t *testing.T) {
	body := renderAbout(t, pageData{Version: "1.0", Licenses: []License{
		{Module: "example.com/<x>", LicenseName: "<b>", Text: "<script>alert(1)</script>"},
	}})
	if strings.Contains(body, "<script>alert") {
		t.Error("license text is not escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Error("escaped license text missing")
	}
}

func TestAboutListsGeneratedLicenses(t *testing.T) {
	// Under ./build.sh test, go generate has run and the embedded list is
	// populated (§11 row 8 / §10 smoke check 5). The skip guard keeps the
	// test honest if a build ever embeds an empty list.
	if len(LoadLicenses()) == 0 {
		t.Skip("licenses.json not generated; run go generate ./...")
	}
	Version = "test"
	defer func() { Version = "" }()
	body := getAbout(t).Body.String()
	for _, want := range []string{"github.com/jackc/pgx/v5", "SortableJS", "<details"} {
		if !strings.Contains(body, want) {
			t.Errorf("about page does not contain %q", want)
		}
	}
}
