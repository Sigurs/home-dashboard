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
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
	"github.com/sigurs/home-dashboard/internal/store"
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
	Register(testMux, testPool, &config.Config{}, testPoller)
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

// resetTables empties the link and router tables between tests so they stay
// independent.
func resetTables(t *testing.T) {
	t.Helper()
	for _, table := range []string{"bookmarks", "bookmark_groups", "shortlinks", "devices", "wan_samples"} {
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

// --- Cross-origin protection ------------------------------------------------------

func TestCrossOriginPOSTForbidden(t *testing.T) {
	resetTables(t)

	paths := []string{"/shortlinks", "/groups", "/bookmarks",
		"/api/shortlinks/order", "/api/groups/order", "/api/bookmarks/order", "/api/import"}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path,
			strings.NewReader(`{"ids":[1]}`))
		req.Header.Set("Origin", "http://evil.example") // cross-origin
		rec := httptest.NewRecorder()
		testMux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST %s cross-origin = %d, want 403", path, rec.Code)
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
	for _, want := range []string{"/static/app.css", "ArgoCD", "Notes", "Chat", "Examples",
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
}

func TestVendoredSortableServed(t *testing.T) {
	// The CSP is script-src 'self', so SortableJS must be served from the
	// app's own origin under /static/vendor/ — check through a mux wired
	// like main.go wires it (web.NewMux provides /static/).
	mux := embedweb.NewMux(nopPinger{})
	Register(mux, testPool, &config.Config{}, testPoller)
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
	// (PLAN.md §7 says "about 150"; recorded in NOTES.md).
	src, err := fs.ReadFile(web.FS, "static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "\n"); n > 250 {
		t.Errorf("app.js is %d lines, budget is 250", n)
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
		Register(mux, testPool, cfg, nil) // no poller: the router panels render the no-data state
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
	// from the configured checks; a check without results yet shows an
	// unknown dot.
	mux := http.NewServeMux()
	Register(mux, testPool, &config.Config{Checks: []config.Check{
		{Name: "Database", Type: "tcp", Target: "db:5432", Group: "local", Interval: "30s", Timeout: "5s"},
	}}, nil) // no poller: the router panels render the no-data state
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Status checks", "Database", "dot unknown", ">local<"} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
	// The placeholder no longer promises status checks in a later phase.
	if strings.Contains(body, "Status checks, electricity") {
		t.Error("placeholder still lists status checks")
	}
}
