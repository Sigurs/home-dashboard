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

// themeDir is the reusable theme's folder; its files are served like any other
// static file.
const themeDir = "/static/night-city/"

func served(t *testing.T, path, contentType string) string {
	t.Helper()
	rec := get(t, path)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), contentType) {
		t.Fatalf("GET %s = %d %q, want 200 %s", path, rec.Code, rec.Header().Get("Content-Type"), contentType)
	}
	return rec.Body.String()
}

var (
	rootBlock   = regexp.MustCompile(`(?s):root\s*\{.*?\}`)
	cssComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	propertyDef = regexp.MustCompile(`(--[\w-]+):\s*([^;]+);`)
	className   = regexp.MustCompile(`\.([a-zA-Z][\w-]*)`)
)

func TestTheme(t *testing.T) {
	theme := served(t, themeDir+"night-city.css", "text/css")
	app := served(t, "/static/app.css", "text/css")
	for file, contentType := range map[string]string{
		"scene.png": "image/png", "scene-2.png": "image/png", "icons.svg": "image/svg+xml",
	} {
		served(t, themeDir+file, contentType)
	}

	root := rootBlock.FindString(theme)
	for _, v := range []string{
		"bg", "bg-dark", "bg-hl", "border", "fg", "fg-dim", "comment", "blue",
		"cyan", "green", "yellow", "orange", "red", "magenta", "teal",
	} {
		// The colon makes "--nc-bg:" distinct from "--nc-bg-dark:".
		if !strings.Contains(root, "--nc-"+v+":") {
			t.Errorf("the theme does not define --nc-%s", v)
		}
	}

	// No colour literals outside the :root blocks.
	literal := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(`)
	for name, css := range map[string]string{"night-city.css": theme, "app.css": app} {
		if m := literal.FindString(rootBlock.ReplaceAllString(css, "")); m != "" {
			t.Errorf("%s: colour literal %s outside :root", name, m)
		}
	}
}

// The theme is copied into other projects, so it must not clash with their
// names or load anything from elsewhere.
func TestThemeIsReusable(t *testing.T) {
	theme := cssComment.ReplaceAllString(served(t, themeDir+"night-city.css", "text/css"), "")
	for _, m := range propertyDef.FindAllStringSubmatch(theme, -1) {
		if !strings.HasPrefix(m[1], "--nc-") {
			t.Errorf("property %s lacks the prefix", m[1])
		}
	}
	files := regexp.MustCompile(`url\([^)]*\)`)
	for _, m := range className.FindAllStringSubmatch(files.ReplaceAllString(theme, ""), -1) {
		if m[1] != "nc" && !strings.HasPrefix(m[1], "nc-") {
			t.Errorf("class %s lacks the prefix", m[1])
		}
	}
	icons := strings.ReplaceAll(served(t, themeDir+"icons.svg", "image/svg+xml"), "http://www.w3.org/2000/svg", "")
	if strings.Contains(theme+icons, "//") || strings.Contains(theme+icons, "data:") {
		t.Error("the theme refers to an external address or a data URI")
	}
}

// DESIGN.md describes the theme for use in other projects. It must name
// exactly the properties and classes that exist, with their real values.
func TestThemeDescriptionMatches(t *testing.T) {
	theme := cssComment.ReplaceAllString(served(t, themeDir+"night-city.css", "text/css"), "")
	design := served(t, themeDir+"DESIGN.md", "text/")
	readme := served(t, themeDir+"README.md", "text/")

	root := rootBlock.FindString(theme)
	defined := map[string]bool{"--nc-i": true, "--nc-size": true} // set on .nc-icon
	for _, m := range propertyDef.FindAllStringSubmatch(root, -1) {
		name, value := m[1], m[2]
		defined[name] = true
		// One table row per property: | `--nc-name` | `value` | meaning |
		if !strings.Contains(design, "| `"+name+"` | `"+value+"` |") {
			t.Errorf("DESIGN.md has no row for %s with the value %s", name, value)
		}
	}
	for _, name := range regexp.MustCompile(`--nc-[a-z-]*[a-z]`).FindAllString(design+readme, -1) {
		if !defined[name] {
			t.Errorf("the documentation names %s, which does not exist", name)
		}
	}

	classes := map[string]bool{"nc": true}
	for _, m := range className.FindAllStringSubmatch(theme, -1) {
		if strings.HasPrefix(m[1], "nc-") {
			classes[m[1]] = true
		}
	}
	named := map[string]bool{}
	for _, m := range regexp.MustCompile(`(-?)\b(nc-[a-z-]*[a-z])`).FindAllStringSubmatch(design+" "+readme, -1) {
		if m[1] == "" { // not the tail of a --nc- property
			named[m[2]] = true
		}
	}
	for c := range named {
		if !classes[c] {
			t.Errorf("the documentation names the class %s, which does not exist", c)
		}
	}
	for c := range classes {
		icon, isIcon := strings.CutPrefix(c, "nc-icon-")
		if c != "nc" && !named[c] && !(isIcon && strings.Contains(design, "`"+icon+"`")) {
			t.Errorf("DESIGN.md does not describe the class %s", c)
		}
	}

	version := regexp.MustCompile(`--nc-version: "([^"]+)"`).FindStringSubmatch(theme)[1]
	header := served(t, themeDir+"night-city.css", "text/css")
	for name, text := range map[string]string{"README.md": readme, "DESIGN.md": design, "night-city.css": header} {
		if !strings.Contains(text, "night-city "+version) {
			t.Errorf("%s does not state version %s", name, version)
		}
	}
}
