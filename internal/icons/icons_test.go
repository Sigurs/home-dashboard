package icons

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/web"
)

// newDB returns a migrated throwaway database, dropped after the test, like
// the tests of internal/store. Without DATABASE_URL the test is skipped.
func newDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; run via ./build.sh test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(ctx) })
	name := fmt.Sprintf("home_dashboard_icons_test_%d", os.Getpid())
	for _, sql := range []string{"DROP DATABASE IF EXISTS " + name, "CREATE DATABASE " + name} {
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := store.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run in reverse order: the pool closes before the drop.
	t.Cleanup(func() { admin.Exec(ctx, "DROP DATABASE "+name) })
	t.Cleanup(pool.Close)
	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return ctx, pool
}

// logBuffer collects the log; the mutex is for the loop's goroutine.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// take returns what was logged since the last call.
func (l *logBuffer) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer l.b.Reset()
	return l.b.String()
}

func captureLog(t *testing.T) *logBuffer {
	t.Helper()
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	log := &logBuffer{}
	slog.SetDefault(slog.New(slog.NewJSONHandler(log, nil)))
	return log
}

func addLink(t *testing.T, pool *pgxpool.Pool, linkURL, iconURL string) store.ShortLink {
	t.Helper()
	link, err := store.CreateShortLink(context.Background(), pool, "T", linkURL, iconURL)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func stored(t *testing.T, pool *pgxpool.Pool) map[string]store.LinkIcon {
	t.Helper()
	icons, err := store.ListLinkIcons(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	return icons
}

func TestFaviconURL(t *testing.T) {
	for _, tc := range []struct{ icon, link, want string }{
		{"https://cdn.example.com/i.png", "https://a.example.com", "https://cdn.example.com/i.png"},
		{"", "https://a.example.com:8443/app?q=1", "https://a.example.com:8443/favicon.ico"},
		{"", "https://user:pass@a.example.com/", "https://a.example.com/favicon.ico"},
		{"", "not a url", ""},
	} {
		if got := FaviconURL(tc.icon, tc.link); got != tc.want {
			t.Errorf("FaviconURL(%q, %q) = %q, want %q", tc.icon, tc.link, got, tc.want)
		}
	}
}

func TestCycle(t *testing.T) {
	ctx, pool := newDB(t)
	log := captureLog(t)
	requests, broken, content := map[string]int{}, false, png
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		if broken || r.URL.Path == "/none.png" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, content)
	})
	f := testFetcher()
	icon := srv.URL + "/favicon.ico"

	// Two links and a bookmark share one icon; a third link has none.
	first := addLink(t, pool, srv.URL+"/a", "")
	second := addLink(t, pool, srv.URL+"/b", "")
	none := addLink(t, pool, srv.URL+"/c", srv.URL+"/none.png?token=secret")
	group, err := store.CreateBookmarkGroup(ctx, pool, "G")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBookmark(ctx, pool, group.ID, "B", srv.URL, "", ""); err != nil {
		t.Fatal(err)
	}
	runCycle(ctx, pool, f)
	before := stored(t, pool)
	if len(before) != 1 || before[icon].Hash == "" || requests["/favicon.ico"] != 1 {
		t.Fatalf("stored %+v after requests %v, want one shared icon", before, requests)
	}

	// One line with the counts, and nothing of the address but the host.
	out := log.take()
	var line struct {
		Level, Msg                                 string
		Links, Addresses, Fetched, Failed, Removed int
		Failures                                   []failure
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("log = %q, want one line", out)
	}
	if err := json.Unmarshal([]byte(out), &line); err != nil {
		t.Fatal(err)
	}
	if line.Level != "INFO" || line.Msg != "icon refresh" || line.Links != 4 || line.Addresses != 2 ||
		line.Fetched != 1 || line.Failed != 1 || line.Removed != 0 || !strings.Contains(out, `"duration_ms":`) {
		t.Errorf("log = %s", out)
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	if len(line.Failures) != 1 || line.Failures[0] != (failure{host, "status 404"}) {
		t.Errorf("failures = %+v", line.Failures)
	}
	for _, secret := range []string{"none.png", "token", "secret"} {
		if strings.Contains(out, secret) {
			t.Errorf("the log contains %q: %s", secret, out)
		}
	}

	// A fresh icon is not requested again; a failed one is.
	runCycle(ctx, pool, f)
	if requests["/favicon.ico"] != 1 || requests["/none.png"] != 2 {
		t.Errorf("requests after the second cycle = %v", requests)
	}

	// An old icon whose refresh fails stays, and the next cycle tries again.
	if _, err := pool.Exec(ctx, `UPDATE link_icons SET fetched_at = now() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	broken = true
	runCycle(ctx, pool, f)
	if got := stored(t, pool)[icon]; got.Hash != before[icon].Hash || requests["/favicon.ico"] != 2 {
		t.Errorf("after a failed refresh: %+v, requests %v", got, requests)
	}
	broken, content = false, png+"new"
	runCycle(ctx, pool, f)
	if got := stored(t, pool)[icon]; got.Hash == before[icon].Hash || time.Since(got.FetchedAt) > time.Hour {
		t.Errorf("after a good refresh: %+v, was %+v", got, before[icon])
	}

	// A failed link query deletes nothing and is an error in the log.
	log.take()
	if _, err := pool.Exec(ctx, `ALTER TABLE bookmarks RENAME TO bookmarks_away`); err != nil {
		t.Fatal(err)
	}
	runCycle(ctx, pool, f)
	if len(stored(t, pool)) != 1 {
		t.Error("a failed link query deleted icons")
	}
	if out := log.take(); !strings.Contains(out, `"level":"ERROR"`) || strings.Count(out, "\n") != 1 {
		t.Errorf("log after a failed query = %q", out)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE bookmarks_away RENAME TO bookmarks`); err != nil {
		t.Fatal(err)
	}

	// The icon stays while one link uses it and goes with the last link.
	for _, id := range []int64{first.ID, second.ID, none.ID} {
		if err := store.DeleteShortLink(ctx, pool, id); err != nil {
			t.Fatal(err)
		}
	}
	runCycle(ctx, pool, f)
	if len(stored(t, pool)) != 1 {
		t.Error("an icon that a bookmark uses was removed")
	}
	if err := store.DeleteBookmarkGroup(ctx, pool, group.ID); err != nil {
		t.Fatal(err)
	}
	log.take()
	runCycle(ctx, pool, f)
	if len(stored(t, pool)) != 0 {
		t.Error("the icon outlived the last link")
	}
	if out := log.take(); !strings.Contains(out, `"removed":1`) {
		t.Errorf("log = %s", out)
	}
}

// One icon that cannot be stored neither stops the others nor goes unnoticed.
func TestCycleSaveFailure(t *testing.T) {
	ctx, pool := newDB(t)
	log := captureLog(t)
	srv := site(t, servePNG)
	addLink(t, pool, srv.URL, srv.URL+"/refused.png")
	addLink(t, pool, srv.URL, srv.URL+"/good.png")
	if _, err := pool.Exec(ctx, `ALTER TABLE link_icons ADD CHECK (source_url NOT LIKE '%refused%')`); err != nil {
		t.Fatal(err)
	}
	runCycle(ctx, pool, testFetcher())
	if icons := stored(t, pool); len(icons) != 1 || icons[srv.URL+"/good.png"].Hash == "" {
		t.Errorf("stored = %+v, want the second icon", icons)
	}
	out := log.take()
	if !strings.Contains(out, `"level":"ERROR"`) || !strings.Contains(out, "not stored") || strings.Contains(out, "refused") {
		t.Errorf("log = %s", out)
	}
}

func TestLoop(t *testing.T) {
	_, pool := newDB(t)
	captureLog(t)
	stop := make(chan struct{})
	hanging := make(chan struct{}, 1)
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hang" {
			hanging <- struct{}{}
			<-stop
			return
		}
		servePNG(w, r)
	})
	defer close(stop)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}

	addLink(t, pool, srv.URL, srv.URL+"/start.png")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refresh, done := make(chan struct{}, 1), make(chan struct{})
	go func() {
		loop(ctx, pool, testFetcher(), refresh)
		close(done)
	}()
	waitFor("the icon at startup", func() bool { return len(stored(t, pool)) == 1 })

	addLink(t, pool, srv.URL, srv.URL+"/new.png")
	refresh <- struct{}{}
	waitFor("the icon of the new link", func() bool { return len(stored(t, pool)) == 2 })

	// Shutting down also ends a fetch that hangs.
	addLink(t, pool, srv.URL, srv.URL+"/hang")
	refresh <- struct{}{}
	<-hanging
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("the loop did not stop with its context")
	}
}

func TestServeIcon(t *testing.T) {
	ctx, pool := newDB(t)
	mux := http.NewServeMux()
	Register(mux, pool)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		web.SecurityHeaders(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	if err := store.SaveLinkIcon(ctx, pool, "https://a.example.com/i.png", "image/png", []byte(png)); err != nil {
		t.Fatal(err)
	}
	hash := stored(t, pool)["https://a.example.com/i.png"].Hash

	rec := get("/icons/" + hash)
	if rec.Code != http.StatusOK || rec.Body.String() != png {
		t.Errorf("GET = %d %q", rec.Code, rec.Body)
	}
	for name, want := range map[string]string{
		"Content-Type":            "image/png",
		"Cache-Control":           "public, max-age=31536000, immutable",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	hits := 0
	srv := site(t, func(w http.ResponseWriter, r *http.Request) { hits++; servePNG(w, r) })
	for _, path := range []string{
		strings.Repeat("0", 64), hash[:63], hash + "00", strings.Repeat("z", 64), "%00", "..%2Fhealthz",
		url.PathEscape("https://a.example.com/i.png"), url.PathEscape(srv.URL + "/i.png"), "http:/a.example.com/i.png",
	} {
		rec := get("/icons/" + path)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "" {
			t.Errorf("GET /icons/%s = %d, Cache-Control %q; want 404 without one", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	if hits != 0 {
		t.Errorf("the route sent %d requests to the address", hits)
	}
}
