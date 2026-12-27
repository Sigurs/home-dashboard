package links

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/github"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/todos"
	embedweb "github.com/sigurs/home-dashboard/internal/web"
	"github.com/sigurs/home-dashboard/web"
)

// The handler tests run against a real database (the compose test profile
// provides one); without DATABASE_URL they skip, so a plain `go test` stays
// usable. Each test file run gets a throwaway database, created and dropped
// around the tests, mirroring the internal/store test pattern.

var (
	testPool    *pgxpool.Pool
	testMux     *http.ServeMux
	fixtureSrv  *httptest.Server
	mikrotikCfg *config.Config
	testPoller  *mikrotik.Poller
	// The "link stored" signal: no fetcher runs here, so a test sees it.
	refreshIcons = make(chan struct{}, 1)
)

func TestMain(m *testing.M) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL not set; skipping links handler tests (run via ./build.sh test)")
		os.Exit(0)
	}
	ctx := context.Background()
	adminURL, cleanup, err := throwawayDatabase(ctx, dbURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "test setup:", err)
		os.Exit(1)
	}
	testPool, err = store.Connect(ctx, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		cleanup()
		os.Exit(1)
	}
	if err := store.Migrate(ctx, testPool); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		testPool.Close()
		cleanup()
		os.Exit(1)
	}
	testMux = http.NewServeMux()
	// The router panels read the poller's state; one poll against the
	// fixtures double populates it (and the devices table) so the index
	// tests see real panel data. The server lives for the whole run.
	fixtureSrv = httptest.NewServer(fixtures.Handler())
	mikrotikCfg = &config.Config{Mikrotik: config.Mikrotik{
		BaseURL: fixtureSrv.URL, User: fixtures.DummyUser, Password: fixtures.DummyPassword,
		WANInterface: "ether1", WiFiSource: "wifi", PollInterval: "10s",
	}}
	testPoller = mikrotik.NewPoller(testPool, mikrotikCfg)
	testPoller.PollOnce(context.Background())
	Register(testMux, testPool, &config.Config{}, testPoller, github.NewPoller(config.GitHub{}), refreshIcons)
	// Wire the todos and checks routes too, the way cmd/dashboard/main.go
	// does, so the index tests and the cross-origin path list see the full
	// mux. The checks reload channel goes nowhere: no reconciler runs in
	// the handler tests, and the buffered send simply fills once.
	todos.Register(testMux, testPool)
	checks.Register(testMux, testPool, make(chan struct{}, 1))
	code := m.Run()
	testPool.Close()
	fixtureSrv.Close()
	cleanup()
	os.Exit(code)
}

type nopPinger struct{}

func (nopPinger) Ping(ctx context.Context) error { return nil }

// throwawayDatabase creates a uniquely named database on the test server so
// every run starts fresh whatever state the db-data volume is in. The
// returned URL points at it; cleanup drops it.
func throwawayDatabase(ctx context.Context, dbURL string) (string, func(), error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	adminURL := *u
	adminURL.Path = "/postgres"
	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		return "", nil, fmt.Errorf("admin connect: %w", err)
	}
	defer admin.Close(ctx)
	name := fmt.Sprintf("home_dashboard_links_test_%d", os.Getpid())
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
		return "", nil, fmt.Errorf("drop database: %w", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		return "", nil, fmt.Errorf("create database: %w", err)
	}
	testURL := *u
	testURL.Path = "/" + name
	cleanup := func() {
		c, err := pgx.Connect(context.Background(), adminURL.String())
		if err == nil {
			c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name)
			c.Close(context.Background())
		}
	}
	return testURL.String(), cleanup, nil
}

// resetTables empties the link, todo, check and router tables between tests
// so they stay independent.
func resetTables(t *testing.T) {
	t.Helper()
	for _, table := range []string{"bookmarks", "bookmark_groups", "shortlinks", "todos",
		"checks", "check_results", "devices", "wan_samples", "link_icons"} {
		if _, err := testPool.Exec(context.Background(),
			"TRUNCATE "+table+" RESTART IDENTITY CASCADE"); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
}

// postForm sends a same-origin form POST through the mux.
func postForm(t *testing.T, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com") // same-origin: CrossOriginProtection passes it
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	return rec
}

func postJSON(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://example.com")
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	return rec
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// --- CRUD -------------------------------------------------------------------

func TestShortLinkCRUD(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	rec := postForm(t, "/shortlinks", url.Values{"title": {"ArgoCD"}, "url": {"https://argo.example.com"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303", rec.Code)
	}
	links, err := store.ListShortLinks(ctx, testPool)
	if err != nil || len(links) != 1 {
		t.Fatalf("after create: %d links, err %v", len(links), err)
	}
	id := links[0].ID

	rec = postForm(t, fmt.Sprintf("/shortlinks/%d", id), url.Values{
		"title": {"Argo CD"}, "url": {"https://cd.example.com"}, "icon_url": {""}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303", rec.Code)
	}
	links, _ = store.ListShortLinks(ctx, testPool)
	if links[0].Title != "Argo CD" || links[0].URL != "https://cd.example.com" {
		t.Errorf("after update: %+v", links[0])
	}

	rec = postForm(t, fmt.Sprintf("/shortlinks/%d/delete", id), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	links, _ = store.ListShortLinks(ctx, testPool)
	if len(links) != 0 {
		t.Errorf("after delete: %d links, want 0", len(links))
	}
}

func TestGroupCRUD(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	rec := postForm(t, "/groups", url.Values{"name": {"Media"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303", rec.Code)
	}
	groups, err := store.ListBookmarkGroups(ctx, testPool)
	if err != nil || len(groups) != 1 || groups[0].Name != "Media" {
		t.Fatalf("after create: %+v, err %v", groups, err)
	}
	id := groups[0].ID

	rec = postForm(t, fmt.Sprintf("/groups/%d", id), url.Values{"name": {"Streaming"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303", rec.Code)
	}
	groups, _ = store.ListBookmarkGroups(ctx, testPool)
	if groups[0].Name != "Streaming" {
		t.Errorf("after update: %+v", groups[0])
	}

	rec = postForm(t, fmt.Sprintf("/groups/%d/delete", id), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	groups, _ = store.ListBookmarkGroups(ctx, testPool)
	if len(groups) != 0 {
		t.Errorf("after delete: %d groups, want 0", len(groups))
	}
}

func TestBookmarkCRUD(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	group, err := store.CreateBookmarkGroup(ctx, testPool, "Media")
	if err != nil {
		t.Fatal(err)
	}
	rec := postForm(t, "/bookmarks", url.Values{
		"group_id": {fmt.Sprint(group.ID)}, "title": {"Jellyfin"},
		"url": {"https://jellyfin.example.com"}, "description": {"Movies"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303", rec.Code)
	}
	bookmarks, err := store.ListBookmarks(ctx, testPool)
	if err != nil || len(bookmarks) != 1 {
		t.Fatalf("after create: %d bookmarks, err %v", len(bookmarks), err)
	}
	id := bookmarks[0].ID

	rec = postForm(t, fmt.Sprintf("/bookmarks/%d", id), url.Values{
		"title": {"Jellyfin"}, "url": {"https://media.example.com"},
		"description": {"TV"}, "icon_url": {""}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303", rec.Code)
	}
	bookmarks, _ = store.ListBookmarks(ctx, testPool)
	if bookmarks[0].URL != "https://media.example.com" || bookmarks[0].Description != "TV" {
		t.Errorf("after update: %+v", bookmarks[0])
	}

	rec = postForm(t, fmt.Sprintf("/bookmarks/%d/delete", id), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	bookmarks, _ = store.ListBookmarks(ctx, testPool)
	if len(bookmarks) != 0 {
		t.Errorf("after delete: %d bookmarks, want 0", len(bookmarks))
	}
}

// Deleting a group takes its bookmarks with it (§5 cascade).
func TestDeleteGroupCascadesBookmarks(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	group, err := store.CreateBookmarkGroup(ctx, testPool, "Temp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBookmark(ctx, testPool, group.ID, "A", "https://a.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBookmark(ctx, testPool, group.ID, "B", "https://b.example.com", "", ""); err != nil {
		t.Fatal(err)
	}

	rec := postForm(t, fmt.Sprintf("/groups/%d/delete", group.ID), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	bookmarks, _ := store.ListBookmarks(ctx, testPool)
	if len(bookmarks) != 0 {
		t.Errorf("bookmarks survived group delete: %d", len(bookmarks))
	}
}

// --- Reorder ------------------------------------------------------------------

func TestReorderWithinGroup(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	group, err := store.CreateBookmarkGroup(ctx, testPool, "G")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, name := range []string{"A", "B", "C"} {
		b, err := store.CreateBookmark(ctx, testPool, group.ID, name,
			"https://"+strings.ToLower(name)+".example.com", "", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}

	// Reverse the order.
	rec := postJSON(t, "/api/bookmarks/order", map[string]any{"ids": []int64{ids[2], ids[1], ids[0]}})
	if rec.Code != http.StatusOK {
		t.Fatalf("order = %d, want 200: %s", rec.Code, rec.Body)
	}
	bookmarks, _ := store.ListBookmarks(ctx, testPool)
	if len(bookmarks) != 3 {
		t.Fatalf("got %d bookmarks", len(bookmarks))
	}
	for i, want := range []int64{ids[2], ids[1], ids[0]} {
		if bookmarks[i].ID != want || bookmarks[i].Position != i {
			t.Errorf("position %d: id %d pos %d, want id %d pos %d",
				i, bookmarks[i].ID, bookmarks[i].Position, want, i)
		}
	}
}

func TestReorderAcrossGroups(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	g1, err := store.CreateBookmarkGroup(ctx, testPool, "One")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := store.CreateBookmarkGroup(ctx, testPool, "Two")
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.CreateBookmark(ctx, testPool, g1.ID, "A", "https://a.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.CreateBookmark(ctx, testPool, g1.ID, "B", "https://b.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.CreateBookmark(ctx, testPool, g2.ID, "C", "https://c.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}

	// Move A and B into group two, in the order B, A; C stays put.
	rec := postJSON(t, "/api/bookmarks/order", map[string]any{
		"ids": []int64{b.ID, a.ID, c.ID}, "group_id": g2.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("order = %d, want 200: %s", rec.Code, rec.Body)
	}
	bookmarks, _ := store.ListBookmarks(ctx, testPool)
	byID := map[int64]store.Bookmark{}
	for _, bm := range bookmarks {
		byID[bm.ID] = bm
	}
	if byID[a.ID].GroupID != g2.ID || byID[a.ID].Position != 1 {
		t.Errorf("A: %+v, want group %d position 1", byID[a.ID], g2.ID)
	}
	if byID[b.ID].GroupID != g2.ID || byID[b.ID].Position != 0 {
		t.Errorf("B: %+v, want group %d position 0", byID[b.ID], g2.ID)
	}
	if byID[c.ID].GroupID != g2.ID || byID[c.ID].Position != 2 {
		t.Errorf("C: %+v, want group %d position 2", byID[c.ID], g2.ID)
	}
}

func TestReorderShortLinksAndGroups(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	s1, err := store.CreateShortLink(ctx, testPool, "One", "https://one.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := store.CreateShortLink(ctx, testPool, "Two", "https://two.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, "/api/shortlinks/order", map[string]any{"ids": []int64{s2.ID, s1.ID}})
	if rec.Code != http.StatusOK {
		t.Fatalf("shortlinks order = %d: %s", rec.Code, rec.Body)
	}
	links, _ := store.ListShortLinks(ctx, testPool)
	if links[0].ID != s2.ID || links[1].ID != s1.ID {
		t.Errorf("shortlink order not applied: %+v", links)
	}

	g1, err := store.CreateBookmarkGroup(ctx, testPool, "One")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := store.CreateBookmarkGroup(ctx, testPool, "Two")
	if err != nil {
		t.Fatal(err)
	}
	rec = postJSON(t, "/api/groups/order", map[string]any{"ids": []int64{g2.ID, g1.ID}})
	if rec.Code != http.StatusOK {
		t.Fatalf("groups order = %d: %s", rec.Code, rec.Body)
	}
	groups, _ := store.ListBookmarkGroups(ctx, testPool)
	if groups[0].ID != g2.ID || groups[1].ID != g1.ID {
		t.Errorf("group order not applied: %+v", groups)
	}
}

// An unknown id must roll the whole transaction back (one transaction
// rewrites position, §6).
func TestReorderUnknownIDChangesNothing(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	s1, err := store.CreateShortLink(ctx, testPool, "One", "https://one.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := store.CreateShortLink(ctx, testPool, "Two", "https://two.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, "/api/shortlinks/order", map[string]any{"ids": []int64{s2.ID, 999999, s1.ID}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("order with unknown id = %d, want 400: %s", rec.Code, rec.Body)
	}
	links, _ := store.ListShortLinks(ctx, testPool)
	if links[0].ID != s1.ID || links[0].Position != 0 || links[1].ID != s2.ID || links[1].Position != 1 {
		t.Errorf("positions changed despite failed reorder: %+v", links)
	}
}

// --- Validation ----------------------------------------------------------------

func TestJavascriptURLRejected(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	// Form POST: redirected back to the index with an error, nothing stored.
	rec := postForm(t, "/shortlinks", url.Values{"title": {"XSS"}, "url": {"javascript:alert(1)"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("form = %d, want 303", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Location"), "error=") {
		t.Errorf("Location %q does not carry an error", rec.Header().Get("Location"))
	}
	links, _ := store.ListShortLinks(ctx, testPool)
	if len(links) != 0 {
		t.Errorf("javascript: URL was stored: %+v", links)
	}

	// Bookmark form too.
	group, err := store.CreateBookmarkGroup(ctx, testPool, "G")
	if err != nil {
		t.Fatal(err)
	}
	rec = postForm(t, "/bookmarks", url.Values{
		"group_id": {fmt.Sprint(group.ID)}, "title": {"XSS"}, "url": {"data:text/html,<script>"}})
	if !strings.Contains(rec.Header().Get("Location"), "error=") {
		t.Errorf("bookmark Location %q does not carry an error", rec.Header().Get("Location"))
	}
	bookmarks, _ := store.ListBookmarks(ctx, testPool)
	if len(bookmarks) != 0 {
		t.Errorf("data: URL was stored: %+v", bookmarks)
	}

	// API import: 400 and the existing data untouched.
	existing, err := store.CreateShortLink(ctx, testPool, "Good", "https://good.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	rec = postJSON(t, "/api/import", store.ExportData{
		ShortLinks: []store.ExportShortLink{{Title: "Evil", URL: "javascript:alert(1)"}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("import with javascript: URL = %d, want 400: %s", rec.Code, rec.Body)
	}
	links, _ = store.ListShortLinks(ctx, testPool)
	if len(links) != 1 || links[0].ID != existing.ID {
		t.Errorf("import replaced data despite invalid entry: %+v", links)
	}
}

func TestTitleLengthValidated(t *testing.T) {
	resetTables(t)
	long := strings.Repeat("x", 101)
	rec := postForm(t, "/shortlinks", url.Values{"title": {long}, "url": {"https://ok.example.com"}})
	if !strings.Contains(rec.Header().Get("Location"), "error=") {
		t.Errorf("101-char title accepted: Location %q", rec.Header().Get("Location"))
	}
	rec = postForm(t, "/shortlinks", url.Values{"title": {"  "}, "url": {"https://ok.example.com"}})
	if !strings.Contains(rec.Header().Get("Location"), "error=") {
		t.Errorf("empty title accepted: Location %q", rec.Header().Get("Location"))
	}
}

// checkRedirect checks where a form handler sends the browser. app.js reads
// this target to tell a rejected change from a stored one: "/" with a
// non-empty error parameter, or exactly "/".
func checkRedirect(t *testing.T, name string, rec *httptest.ResponseRecorder, rejected bool) {
	t.Helper()
	if rec.Code != http.StatusSeeOther {
		t.Errorf("%s = %d, want 303", name, rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !rejected {
		if loc != "/" {
			t.Errorf("%s: Location %q, want /", name, loc)
		}
		return
	}
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("%s: Location %q: %v", name, loc, err)
	}
	if u.Path != "/" || u.Query().Get("error") == "" {
		t.Errorf("%s: Location %q, want / with an error", name, loc)
	}
}

func TestFormRedirectTargets(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	link, err := store.CreateShortLink(ctx, testPool, "Link", "https://link.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateBookmarkGroup(ctx, testPool, "Group")
	if err != nil {
		t.Fatal(err)
	}
	groupID := fmt.Sprint(group.ID)
	bookmark, err := store.CreateBookmark(ctx, testPool, group.ID, "Mark", "https://mark.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}

	badURL := url.Values{"title": {"T"}, "url": {"172.20.1.1:80"}, "group_id": {groupID}}
	goodURL := url.Values{"title": {"T"}, "url": {"http://172.20.1.1:80"}, "group_id": {groupID}}
	badName, goodName := url.Values{"name": {"  "}}, url.Values{"name": {"N"}}
	for _, tc := range []struct {
		path      string
		bad, good url.Values
	}{
		{"/shortlinks", badURL, goodURL},
		{fmt.Sprintf("/shortlinks/%d", link.ID), badURL, goodURL},
		{"/groups", badName, goodName},
		{"/groups/" + groupID, badName, goodName},
		{"/bookmarks", badURL, goodURL},
		{fmt.Sprintf("/bookmarks/%d", bookmark.ID), badURL, goodURL},
	} {
		checkRedirect(t, "rejected "+tc.path, postForm(t, tc.path, tc.bad), true)
		checkRedirect(t, "stored "+tc.path, postForm(t, tc.path, tc.good), false)
	}
}

// --- Cross-origin protection ------------------------------------------------------

func TestCrossOriginPOSTForbidden(t *testing.T) {
	resetTables(t)

	paths := []string{"/shortlinks", "/groups", "/bookmarks",
		"/api/shortlinks/order", "/api/groups/order", "/api/bookmarks/order", "/api/import",
		"/todos", "/todos/1", "/todos/1/delete", "/todos/1/done", "/api/todos/order",
		"/prs/refresh"}
	// "null" is what a sandboxed iframe on any site sends.
	for _, origin := range []string{"http://evil.example", "null"} {
		for _, path := range paths {
			req := httptest.NewRequest(http.MethodPost, path,
				strings.NewReader(`{"ids":[1]}`))
			req.Header.Set("Origin", origin) // cross-origin
			rec := httptest.NewRecorder()
			testMux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("POST %s from %s = %d, want 403", path, origin, rec.Code)
			}
		}
	}
}

func TestSameOriginPOSTWorks(t *testing.T) {
	resetTables(t)
	rec := postForm(t, "/shortlinks", url.Values{"title": {"Same"}, "url": {"https://same.example.com"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("same-origin POST = %d, want 303", rec.Code)
	}
	// And a request with no Origin at all (curl, tests) is not cross-origin.
	req := httptest.NewRequest(http.MethodPost, "/shortlinks",
		strings.NewReader(url.Values{"title": {"NoOrigin"}, "url": {"https://no.example.com"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("header-less POST = %d, want 303", rec.Code)
	}
}

// --- Export / import ----------------------------------------------------------------

func TestExportImportRoundTrip(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	group, err := store.CreateBookmarkGroup(ctx, testPool, "Media")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateShortLink(ctx, testPool, "ArgoCD", "https://argo.example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBookmark(ctx, testPool, group.ID, "Jellyfin",
		"https://jellyfin.example.com", "Movies", ""); err != nil {
		t.Fatal(err)
	}
	// Todos ride along: one undated high-priority todo with a due date,
	// one done low-priority todo without.
	if _, err := store.CreateTodo(ctx, testPool, "Buy milk", "high", "2030-01-15"); err != nil {
		t.Fatal(err)
	}
	doneTodo, err := store.CreateTodo(ctx, testPool, "Old chore", "low", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetTodoDone(ctx, testPool, doneTodo.ID, true); err != nil {
		t.Fatal(err)
	}

	// Export.
	rec := get(t, "/api/export")
	if rec.Code != http.StatusOK {
		t.Fatalf("export = %d, want 200", rec.Code)
	}
	var exported store.ExportData
	if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil {
		t.Fatalf("export JSON: %v", err)
	}
	if len(exported.ShortLinks) != 1 || len(exported.Groups) != 1 ||
		len(exported.Groups[0].Bookmarks) != 1 {
		t.Fatalf("unexpected export shape: %+v", exported)
	}
	if exported.Todos == nil || len(*exported.Todos) != 2 {
		t.Fatalf("export missing todos: %+v", exported.Todos)
	}
	if td := (*exported.Todos)[0]; td.Title != "Buy milk" || td.DueDate != "2030-01-15" ||
		td.Priority != "high" || td.Done {
		t.Errorf("exported todo = %+v", td)
	}
	if td := (*exported.Todos)[1]; td.DueDate != "" || !td.Done {
		t.Errorf("exported done todo = %+v", td)
	}

	// Wipe everything, then import the export back (raw JSON body, as curl
	// would send it).
	resetTables(t)
	req := httptest.NewRequest(http.MethodPost, "/api/import",
		strings.NewReader(string(rec.Body.Bytes())))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import = %d, want 200: %s", rec.Code, rec.Body)
	}

	// Re-export: identical to the first export.
	rec = get(t, "/api/export")
	var reexported store.ExportData
	if err := json.Unmarshal(rec.Body.Bytes(), &reexported); err != nil {
		t.Fatal(err)
	}
	firstJSON, _ := json.Marshal(exported)
	secondJSON, _ := json.Marshal(reexported)
	if string(firstJSON) != string(secondJSON) {
		t.Errorf("round trip changed data:\n%s\n%s", firstJSON, secondJSON)
	}
}

// The import form (textarea, no JS) posts a form field named "json".
func TestImportFormRedirects(t *testing.T) {
	resetTables(t)
	body := `{"shortlinks":[{"title":"Form","url":"https://form.example.com"}],"groups":[]}`
	form := url.Values{"json": {body}}
	req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("form import = %d, want 303", rec.Code)
	}
	links, _ := store.ListShortLinks(context.Background(), testPool)
	if len(links) != 1 || links[0].Title != "Form" {
		t.Errorf("form import did not replace data: %+v", links)
	}

	// The no-JS textarea form imports todos too when the JSON carries the
	// key (owner: key-presence semantics — the form above has no todos
	// key and must leave the stored todos untouched).
	ctx := context.Background()
	if _, err := store.CreateTodo(ctx, testPool, "Keep me", "medium", ""); err != nil {
		t.Fatal(err)
	}
	form = url.Values{"json": {`{"shortlinks":[],"groups":[],"todos":[{"title":"Imported","priority":"high","done":false}]}`}}
	req = httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("form import with todos = %d, want 303", rec.Code)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if len(todos) != 1 || todos[0].Title != "Imported" || todos[0].Priority != "high" {
		t.Errorf("form import did not replace todos: %+v", todos)
	}
}

// An import JSON without a todos key (an export from before todos
// existed) replaces the links and bookmarks but leaves the stored todos
// untouched (owner: a stale export must not wipe todos).
func TestImportWithoutTodosKeyLeavesTodos(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	kept, err := store.CreateTodo(ctx, testPool, "Keep me", "medium", "")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"shortlinks":[{"title":"Legacy","url":"https://legacy.example.com"}],"groups":[]}`
	req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy import = %d, want 200: %s", rec.Code, rec.Body)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if len(todos) != 1 || todos[0].ID != kept.ID {
		t.Errorf("legacy import touched todos: %+v", todos)
	}
	links, _ := store.ListShortLinks(ctx, testPool)
	if len(links) != 1 || links[0].Title != "Legacy" {
		t.Errorf("legacy import did not replace links: %+v", links)
	}
}

// An invalid todo rejects the whole import atomically: the previous data,
// links and todos alike, is untouched (same contract as an invalid link).
func TestImportInvalidTodoRejected(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	if _, err := store.CreateShortLink(ctx, testPool, "Good", "https://good.example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTodo(ctx, testPool, "Keep me", "medium", ""); err != nil {
		t.Fatal(err)
	}
	body := `{"shortlinks":[],"groups":[],"todos":[{"title":"Bad","priority":"urgent","done":false}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("import with invalid todo = %d, want 400: %s", rec.Code, rec.Body)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if len(todos) != 1 || todos[0].Title != "Keep me" {
		t.Errorf("invalid import changed todos: %+v", todos)
	}
	links, _ := store.ListShortLinks(ctx, testPool)
	if len(links) != 1 || links[0].Title != "Good" {
		t.Errorf("invalid import changed links: %+v", links)
	}
}

// --- Seeding ------------------------------------------------------------------------

func TestSeedIfEmpty(t *testing.T) {
	resetTables(t)
	ctx := context.Background()

	if err := store.SeedIfEmpty(ctx, testPool); err != nil {
		t.Fatal(err)
	}
	links, err := store.ListShortLinks(ctx, testPool)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	for _, l := range links {
		titles[l.Title] = true
	}
	for _, want := range []string{"ArgoCD", "Notes", "Chat"} {
		if !titles[want] {
			t.Errorf("seed missing short link %q (got %v)", want, titles)
		}
	}
	groups, _ := store.ListBookmarkGroups(ctx, testPool)
	if len(groups) != 1 {
		t.Errorf("seed: %d groups, want 1", len(groups))
	}
	bookmarks, _ := store.ListBookmarks(ctx, testPool)
	if len(bookmarks) == 0 {
		t.Error("seed group has no bookmarks")
	}

	// Second run: nothing changes.
	if err := store.SeedIfEmpty(ctx, testPool); err != nil {
		t.Fatal(err)
	}
	links2, _ := store.ListShortLinks(ctx, testPool)
	if len(links2) != len(links) {
		t.Errorf("second seed changed shortlinks: %d → %d", len(links), len(links2))
	}

	// Non-empty tables are left alone: add a row, seed again, count stable.
	if _, err := store.CreateShortLink(ctx, testPool, "Extra", "https://extra.example.com", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedIfEmpty(ctx, testPool); err != nil {
		t.Fatal(err)
	}
	links3, _ := store.ListShortLinks(ctx, testPool)
	if len(links3) != len(links2)+1 {
		t.Errorf("seed touched non-empty tables: %d → %d", len(links2), len(links3))
	}
}

// --- Index page ------------------------------------------------------------------------

func TestIndexPage(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	if err := store.SeedIfEmpty(ctx, testPool); err != nil {
		t.Fatal(err)
	}

	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"/static/night-city/night-city.css", "/static/app.css", "ArgoCD", "Notes", "Chat", "Examples",
		"/static/vendor/sortable/sortable.min.js", "/static/app.js", `id="search"`, "edit-toggle",
		`href="/about"`} {
		if !strings.Contains(body, want) {
			t.Errorf("index page does not contain %q", want)
		}
	}
	// The phase-3 about placeholder is gone (PLAN.md §9).
	if strings.Contains(body, "arrives in phase 8") {
		t.Error("index page still carries the about placeholder")
	}
	// Icons fall back to the origin favicon when icon_url is empty (§6).
	if !strings.Contains(body, "https://argo.example.com/favicon.ico") {
		t.Error("index page does not use the origin favicon fallback")
	}
	// Short links and bookmarks open in a new tab, internal links do not.
	for _, want := range []string{
		`<a href="https://argo.example.com" target="_blank" rel="noopener">ArgoCD</a>`,
		`<a href="https://go.dev" target="_blank" rel="noopener">Go</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page does not contain %q", want)
		}
	}
	for _, href := range []string{"/about", "/api/export"} {
		_, tag, found := strings.Cut(body, `<a href="`+href+`"`)
		tag, _, _ = strings.Cut(tag, ">")
		if !found || strings.Contains(tag, "target") {
			t.Errorf("the link to %s is missing or has a target", href)
		}
	}
}

// --- Todos panel -------------------------------------------------------------------

func TestIndexRendersTodosPanel(t *testing.T) {
	// The todos panel is server-rendered on the index page: urgency
	// classes on the due dates, priority badges, and the completed todo
	// behind the "Show completed" disclosure — never in the main list.
	resetTables(t)
	ctx := context.Background()
	day := func(offset int) string {
		return time.Now().AddDate(0, 0, offset).Format("2006-01-02")
	}
	if _, err := store.CreateTodo(ctx, testPool, "Overdue errand", "high", day(-1)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTodo(ctx, testPool, "Due today", "medium", day(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTodo(ctx, testPool, "Soon task", "low", day(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTodo(ctx, testPool, "Later task", "medium", day(10)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTodo(ctx, testPool, "Undated chore", "high", ""); err != nil {
		t.Fatal(err)
	}
	doneTodo, err := store.CreateTodo(ctx, testPool, "Done chore", "low", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetTodoDone(ctx, testPool, doneTodo.ID, true); err != nil {
		t.Fatal(err)
	}

	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{">Todos<", "due-red", "due-yellow", "due-green",
		"prio-high", "prio-medium", "prio-low",
		`id="show-completed"`, "Show completed (1)"} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}

	// The active list and the completed section are separate: the done
	// todo lives only in the completed section (hidden by CSS by default
	// behind the disclosure — the only reveal path).
	mainStart := strings.Index(body, `<ul class="todos-list nc-list">`)
	completedStart := strings.Index(body, `<ul class="todos-completed nc-list">`)
	if mainStart == -1 || completedStart == -1 || completedStart < mainStart {
		t.Fatalf("todos lists not rendered in order: main=%d completed=%d", mainStart, completedStart)
	}
	mainList := body[mainStart:completedStart]
	// Bound the completed slice at the todos section's end so the
	// control checks below only see the panel.
	completedEnd := strings.Index(body[completedStart:], "</section>")
	if completedEnd == -1 {
		t.Fatal("todos section is not closed")
	}
	completedList := body[completedStart : completedStart+completedEnd]
	for _, want := range []string{"Overdue errand", "Due today", "Soon task", "Later task", "Undated chore"} {
		if !strings.Contains(mainList, want) {
			t.Errorf("active list is missing %q", want)
		}
	}
	if strings.Contains(mainList, "Done chore") {
		t.Error("completed todo leaked into the active list")
	}
	if !strings.Contains(completedList, "Done chore") {
		t.Error("completed section is missing the done todo")
	}
	// app.js places a todo in its undo window by position.
	if !strings.Contains(mainList, `data-position="0"`) {
		t.Error("active list is missing the first todo's position")
	}
	if !strings.Contains(completedList, `data-position="5"`) {
		t.Error("completed section is missing the done todo's position")
	}

	// Owner revision: the panel's controls are always visible — the
	// quick-add row posts the create route, and every row carries its
	// handle and actions without any edit-mode gating.
	if !strings.Contains(body, `class="todo-add"`) || !strings.Contains(body, `action="/todos"`) {
		t.Error("index page is missing the always-visible quick-add row")
	}
	for name, list := range map[string]string{"active": mainList, "completed": completedList} {
		for _, want := range []string{"drag-handle", "todo-done", "todo-actions", "item-edit", "/delete"} {
			if !strings.Contains(list, want) {
				t.Errorf("%s todo list is missing %q (controls must work outside edit mode)", name, want)
			}
		}
		if strings.Contains(list, "edit-only") {
			t.Errorf("%s todo list still gates a control behind edit mode", name)
		}
	}
}

// Owner revision: the todos panel sits directly under the bookmark groups —
// both inside the .left-col wrapper that owns the bookmarks grid area
// (app.css), so no gap opens between them whatever height the middle and
// right columns have.
func TestIndexTodosWrappedWithBookmarks(t *testing.T) {
	resetTables(t)
	body := get(t, "/").Body.String()
	wrapper := strings.Index(body, `<div class="left-col">`)
	bookmarks := strings.Index(body, `<section class="bookmarks-area"`)
	todos := strings.Index(body, `<section class="nc-panel todos"`)
	checks := strings.Index(body, `<section class="nc-panel status-checks"`)
	if wrapper == -1 || bookmarks == -1 || todos == -1 || checks == -1 {
		t.Fatalf("expected structure not found: wrapper=%d bookmarks=%d todos=%d checks=%d",
			wrapper, bookmarks, todos, checks)
	}
	if !(wrapper < bookmarks && bookmarks < todos && todos < checks) {
		t.Errorf("expected wrapper → bookmarks → todos → status-checks order, got %d/%d/%d/%d",
			wrapper, bookmarks, todos, checks)
	}
}

// The .right-col wrapper stacks the right column of the two-column layout on
// its own (app.css). The wifi panel stays outside it: it belongs below the
// left column.
func TestIndexRightColumnWrapper(t *testing.T) {
	resetTables(t)
	body := get(t, "/").Body.String()
	pos := 0
	for _, want := range []string{
		`<div class="right-col">`,
		`<section class="nc-panel status-checks"`,
		`<section class="nc-panel electricity"`,
		`<section class="nc-panel router-internet"`,
		`<section class="nc-panel router-devices"`,
		"</section>\n\t\t</div>",
		`<section class="nc-panel router-wifi"`,
	} {
		i := strings.Index(body[pos:], want)
		if i == -1 {
			t.Fatalf("%q is missing or out of order", want)
		}
		pos += i + len(want)
	}
}

func TestIndexTodosEmptyState(t *testing.T) {
	// No todos: the empty-state line and no disclosure (it would disclose
	// nothing). With the only todo done, the disclosure appears with its
	// count.
	resetTables(t)
	ctx := context.Background()

	body := get(t, "/").Body.String()
	if !strings.Contains(body, "No todos yet.") {
		t.Error("empty todos: no empty-state message")
	}
	if strings.Contains(body, "show-completed") {
		t.Error("empty todos: disclosure rendered with nothing to disclose")
	}

	td, err := store.CreateTodo(ctx, testPool, "Only todo", "medium", "")
	if err != nil {
		t.Fatal(err)
	}
	body = get(t, "/").Body.String()
	if strings.Contains(body, "No todos yet.") {
		t.Error("with one todo: empty-state message still shown")
	}
	if strings.Contains(body, "show-completed") {
		t.Error("no completed todos: disclosure still rendered")
	}
	if err := store.SetTodoDone(ctx, testPool, td.ID, true); err != nil {
		t.Fatal(err)
	}
	body = get(t, "/").Body.String()
	if !strings.Contains(body, `id="show-completed"`) || !strings.Contains(body, "Show completed (1)") {
		t.Error("completed todo: disclosure not rendered with its count")
	}

	// A failing todos query degrades the panel to its empty state and
	// never fails the page (same contract as the other panels). Break it
	// by renaming the table away and renaming it back: no migration
	// bookkeeping to unwind (a DROP would make Migrate re-run later
	// versions too, once their version rows are forgotten).
	if _, err := testPool.Exec(ctx, `ALTER TABLE todos RENAME TO todos_bak`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := testPool.Exec(ctx, `ALTER TABLE todos_bak RENAME TO todos`); err != nil {
			t.Errorf("restore todos: %v", err)
		}
	}()
	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Errorf("GET / with a broken todos table = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "No todos yet.") {
		t.Error("degraded todos panel does not render the empty state")
	}
}

func TestFragmentTodosNotLive(t *testing.T) {
	// The todos panel is deliberately not a live /fragment section (a
	// periodic swap would clobber in-progress edits), so its name 404s
	// like any other name outside the whitelist.
	rec := get(t, "/fragment/todos")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /fragment/todos = %d, want 404", rec.Code)
	}
}

func TestVendoredSortableServed(t *testing.T) {
	// The CSP is script-src 'self', so SortableJS must be served from the
	// app's own origin under /static/vendor/ — check through a mux wired
	// like main.go wires it (web.NewMux provides /static/).
	mux := embedweb.NewMux(nopPinger{})
	Register(mux, testPool, &config.Config{}, testPoller, github.NewPoller(config.GitHub{}), refreshIcons)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/vendor/sortable/sortable.min.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/vendor/sortable/sortable.min.js = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Sortable 1.15.7") {
		t.Error("served SortableJS is not version 1.15.7")
	}
}

func TestAppJSSizeBudget(t *testing.T) {
	// app.js is progressive enhancement only; the budget keeps it from
	// growing into the application (§6 of PLAN.md). Raised 150 → 200 when
	// the owner-requested public-IP blur-reveal added ~37 lines, and
	// 200 → 250 when the electricity-chart cursor tooltip added ~21
	// (PLAN.md §7 says "about 150"; recorded in NOTES.md). 250 → 300 when
	// forms began to keep their input after a rejected change. 300 → 320
	// for the undo window of a todo marked done. 320 → 380 for edit mode
	// that survives a change, the mark on outdated sections and the check
	// test (openspec change edit-stale-test-usability). 380 → 450 for the
	// todo panel's updates in place (openspec change todo-inplace-updates).
	// 450 → 460 for icons that failed before the script ran (openspec change
	// cached-link-icons). 460 → 480 for the manual refresh of the pull
	// requests (openspec change refresh-pull-requests).
	src, err := fs.ReadFile(web.FS, "static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "\n"); n > 480 {
		t.Errorf("app.js is %d lines, budget is 480", n)
	}
}

// app.js submits the add and edit forms itself so that a rejected change keeps
// its input, and picks them by class. It also submits every form in the todo
// panel. This fails when a form is left out, or when a new kind of form is not
// listed here.
func TestIndexFormsSubmittedByScript(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	if _, err := store.CreateShortLink(ctx, testPool, "Link", "https://link.example.com", ""); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateBookmarkGroup(ctx, testPool, "Group")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBookmark(ctx, testPool, group.ID, "Mark", "https://mark.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateCheck(ctx, testPool, store.Check{Name: "Check", Type: "tcp", Target: "db:5432"}); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Active", "Completed"} {
		if _, err := store.CreateTodo(ctx, testPool, title, "low", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetTodoDone(ctx, testPool, 2, true); err != nil {
		t.Fatal(err)
	}

	src, err := fs.ReadFile(web.FS, "static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `"form.nc-form:not([data-confirm]), form.add-group, form.todo-add"`) {
		t.Error("app.js does not use the selector this test checks")
	}
	if !strings.Contains(string(src), ".todos form") {
		t.Error("app.js does not submit the forms of the todo panel")
	}

	// Every form on the page, and whether the script submits it.
	want := map[string]bool{
		"/shortlinks": true, "/shortlinks/1": true, "/shortlinks/1/delete": false,
		"/groups": true, "/groups/1": true, "/groups/1/delete": false,
		"/bookmarks": true, "/bookmarks/1": true, "/bookmarks/1/delete": false,
		"/checks": true, "/checks/1": true, "/checks/1/delete": false,
		"/todos": true, "/todos/1": true, "/todos/1/delete": true, "/todos/1/done": true,
		"/todos/2": true, "/todos/2/delete": true, "/todos/2/done": true,
		"/api/import": false,
	}
	action := regexp.MustCompile(`action="([^"]*)"`)
	class := regexp.MustCompile(`class="([^"]*)"`)
	seen := map[string]bool{}
	body := get(t, "/").Body.String()
	panel := todosPanel(t, body)
	for _, tag := range regexp.MustCompile(`<form[^>]*>`).FindAllString(body, -1) {
		path := action.FindStringSubmatch(tag)[1]
		var classes []string
		if m := class.FindStringSubmatch(tag); m != nil {
			classes = strings.Fields(m[1])
		}
		selected := slices.Contains(classes, "nc-form") && !strings.Contains(tag, "data-confirm") ||
			slices.Contains(classes, "add-group") || slices.Contains(classes, "todo-add") ||
			strings.Contains(panel, tag)
		if wanted, known := want[path]; !known || selected != wanted {
			t.Errorf("form %s: submitted by the script = %v, want %v (listed: %v)", path, selected, wanted, known)
		}
		seen[path] = true
	}
	for path := range want {
		if !seen[path] {
			t.Errorf("form %s is not on the page", path)
		}
	}
}

// todosPanel returns the one section with the class todos.
func todosPanel(t *testing.T, body string) string {
	t.Helper()
	panels := regexp.MustCompile(`(?s)<section class="nc-panel todos".*?</section>`).FindAllString(body, -1)
	if len(panels) != 1 {
		t.Fatalf("%d todo panels, want 1", len(panels))
	}
	return panels[0]
}

// app.js replaces the content of the todo panel with that of a new page. It
// finds the parts by this markup.
func TestIndexTodosMarkupForScript(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	for _, title := range []string{"Active", "Completed"} {
		if _, err := store.CreateTodo(ctx, testPool, title, "low", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetTodoDone(ctx, testPool, 2, true); err != nil {
		t.Fatal(err)
	}
	body := get(t, "/").Body.String()
	panel := todosPanel(t, body)
	for _, part := range []string{`class="todo-add"`, `id="show-completed"`,
		`<ul class="todos-list `, `<ul class="todos-completed `} {
		if n := strings.Count(panel, part); n != 1 {
			t.Errorf("%d times %s in the panel, want 1", n, part)
		}
	}
	rows := regexp.MustCompile(`(?s)<li class="nc-row todo.*?</li>`).FindAllString(panel, -1)
	if len(rows) != 2 {
		t.Fatalf("%d todo rows, want 2", len(rows))
	}
	for i, row := range rows {
		action := fmt.Sprintf(`action="/todos/%d`, i+1)
		for _, part := range []string{fmt.Sprintf(`data-id="%d"`, i+1), `data-position="`, `class="item-edit"`,
			action + `"`, action + `/done"`, action + `/delete"`} {
			if n := strings.Count(row, part); n != 1 {
				t.Errorf("%d times %s in row %d, want 1", n, part, i+1)
			}
			if strings.HasPrefix(part, "action") && strings.Count(body, part) != 1 {
				t.Errorf("%s is not unique on the page", part)
			}
		}
	}
}

// The pencil is the only control that turns on edit mode. The top bar's + is the
// one of the add-short-link form, which app.css shows in edit mode only.
func TestIndexTopBarControls(t *testing.T) {
	resetTables(t)
	body := get(t, "/").Body.String()
	if n := strings.Count(body, `<label for="edit-toggle"`); n != 1 {
		t.Errorf("%d labels for the edit toggle, want 1", n)
	}
	if !strings.Contains(body, `<label for="edit-toggle" class="nc-iconbtn" title="Edit mode">`) {
		t.Error("the pencil label for the edit toggle is missing")
	}
	nav := regexp.MustCompile(`(?s)<nav.*?</nav>`).FindString(body)
	if n := strings.Count(nav, "nc-icon-plus"); n != 1 {
		t.Errorf("%d + icons in the top bar, want 1", n)
	}
	if !regexp.MustCompile(`<li class="edit-only add-new">\s*<details>\s*<summary[^>]*aria-label="Add short link"`).MatchString(nav) {
		t.Error("the add-short-link control is missing from the top bar")
	}
}

// A browser may restore a checkbox on reload, but edit mode must start off.
func TestIndexEditToggleNotRestored(t *testing.T) {
	resetTables(t)
	tag := regexp.MustCompile(`<input[^>]*id="edit-toggle"[^>]*>`).FindString(get(t, "/").Body.String())
	if !strings.Contains(tag, `autocomplete="off"`) {
		t.Errorf("edit toggle %q is missing autocomplete=\"off\"", tag)
	}
}

// Both check forms have one test button, which must not submit the form, and
// one empty place for the result.
func TestIndexCheckFormsHaveTest(t *testing.T) {
	resetTables(t)
	if _, err := store.CreateCheck(context.Background(), testPool,
		store.Check{Name: "Check", Type: "tcp", Target: "db:5432"}); err != nil {
		t.Fatal(err)
	}
	forms := regexp.MustCompile(`(?s)<form class="[^"]*check-form".*?</form>`).FindAllString(get(t, "/").Body.String(), -1)
	if len(forms) != 2 {
		t.Fatalf("%d check forms, want the edit and the add form", len(forms))
	}
	for i, form := range forms {
		if strings.Count(form, "check-test") != 1 ||
			strings.Count(form, `<button type="button" class="check-test">`) != 1 {
			t.Errorf("form %d: want one test button of type button", i)
		}
		if strings.Count(form, "<output") != 1 ||
			strings.Count(form, `<output class="check-result"></output>`) != 1 {
			t.Errorf("form %d: want one empty output", i)
		}
	}
}

func TestIndexRendersWebSearchURL(t *testing.T) {
	// phase-05b: the configured web-search URL reaches the page as the
	// search input's data-websearch attribute; unset → empty attribute
	// (no web search).
	resetTables(t)
	ctx := context.Background()
	if err := store.SeedIfEmpty(ctx, testPool); err != nil {
		t.Fatal(err)
	}

	getIndex := func(cfg *config.Config) string {
		mux := http.NewServeMux()
		Register(mux, testPool, cfg, nil, github.NewPoller(config.GitHub{}), nil) // no poller: the router panels render the no-data state
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		return rec.Body.String()
	}

	body := getIndex(&config.Config{WebSearchURL: "http://searx.example.com"})
	if !strings.Contains(body, `data-websearch="http://searx.example.com"`) {
		t.Error("search input does not carry the configured web-search URL")
	}
	body = getIndex(&config.Config{})
	if !strings.Contains(body, `data-websearch=""`) {
		t.Error("unset websearch_url should render an empty data-websearch attribute")
	}
}

func TestIndexRendersChecksPanel(t *testing.T) {
	// §7/§6: the status checks panel is server-rendered on the index page
	// from the checks table; a check without results yet shows an unknown
	// dot. (The definitions are database-backed now — the config only
	// seeds them at startup.)
	resetTables(t)
	ctx := context.Background()
	if _, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "Database", Type: "tcp", Target: "db:5432", Group: "local",
		Interval: "30s", Timeout: "5s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "Secret box", Type: "tcp", Target: "10.0.0.1:22", Private: true,
		Interval: "30s", Timeout: "5s"}); err != nil {
		t.Fatal(err)
	}
	// A check with SNMP on and metrics from a host that sends markup.
	if _, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "NAS", Type: "tcp", Target: "nas.lan:22", SNMPEnabled: true, SNMPHost: "nas.lan:1161"}); err != nil {
		t.Fatal(err)
	}
	pct := 81
	if err := store.InsertCheckResult(ctx, testPool, store.CheckResult{Name: "NAS", CheckedAt: time.Now(), OK: true,
		DiskPct: &pct, DiskName: "/<b>x", DiskDetail: "/<b>x 81%"}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, testPool, &config.Config{}, nil, github.NewPoller(config.GitHub{}), nil) // no poller: the router panels render the no-data state
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	// One metrics line (only NAS has SNMP on) with one meter: values that were
	// not reported show "—". The disk name is escaped, and the edit form is
	// pre-filled with the switch and host.
	if n := strings.Count(body, `class="host-metrics"`); n != 1 {
		t.Errorf("%d metrics lines, want 1", n)
	}
	if n := strings.Count(body, "<meter"); n != 1 {
		t.Errorf("%d meters, want 1", n)
	}
	for _, want := range []string{`<span class="nc-num">—</span>`, `<span class="nc-num">81%</span>`,
		`value="81" aria-label="Disk /&lt;b&gt;x"`, `name="snmp_enabled" checked`,
		`name="snmp_host" value="nas.lan:1161"`} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
	if strings.Contains(body, "/<b>x") {
		t.Error("disk name rendered as markup")
	}
	for _, want := range []string{"Status checks", "Database", "nc-icon-unknown", ">local<"} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
	// The placeholder no longer promises status checks in a later phase.
	if strings.Contains(body, "Status checks, electricity") {
		t.Error("placeholder still lists status checks")
	}
	// Per-check privacy (owner request): a private check's name renders
	// with the blur-and-click reveal markup; a normal check's does not.
	if !strings.Contains(body, `data-reveal="Secret box"`) ||
		!strings.Contains(body, `class="check-name secret"`) {
		t.Error("private check is missing the secret reveal markup")
	}
	if !strings.Contains(body, `<span class="check-name">Database</span>`) {
		t.Error("non-private check should render a plain check-name span")
	}
	// The edit-mode controls (db-backed-checks): a drag handle, an edit
	// popover posting to /checks/{id} with the stored values pre-filled, a
	// delete form with its confirm, and the add form posting to /checks.
	if !strings.Contains(body, `class="drag-handle edit-only"`) {
		t.Error("check row is missing the edit-only drag handle")
	}
	if !strings.Contains(body, `action="/checks"`) {
		t.Error("index page is missing the add-check form")
	}
	if !strings.Contains(body, `name="target" value="db:5432"`) {
		t.Error("edit form is not pre-filled from the stored check")
	}
	if !strings.Contains(body, `data-confirm="Delete Database?"`) {
		t.Error("check delete form is missing its confirm")
	}
	for _, want := range []string{`name="tls_skip_verify"`, `name="private"`,
		`name="expect_status"`, `name="interval"`, `name="timeout"`, `name="group"`} {
		if !strings.Contains(body, want) {
			t.Errorf("check edit form is missing the %s field", want)
		}
	}
}
