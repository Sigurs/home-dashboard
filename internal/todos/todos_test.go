package todos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The handler tests run against a real database (the compose test profile
// provides one); without DATABASE_URL they skip, so a plain `go test` stays
// usable. Each run gets a throwaway database, created and dropped around
// the tests, mirroring the internal/links test pattern — including the
// local helper copies, because those live in the links package.

var (
	testPool *pgxpool.Pool
	testMux  *http.ServeMux
)

func TestMain(m *testing.M) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL not set; skipping todos handler tests (run via ./build.sh test)")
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
	Register(testMux, testPool)
	code := m.Run()
	testPool.Close()
	cleanup()
	os.Exit(code)
}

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
	name := fmt.Sprintf("home_dashboard_todos_test_%d", os.Getpid())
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

// resetTodos empties the todos table between tests so they stay independent.
func resetTodos(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(),
		"TRUNCATE todos RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate todos: %v", err)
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

// --- CRUD -------------------------------------------------------------------

func TestTodoCRUD(t *testing.T) {
	resetTodos(t)
	ctx := context.Background()

	rec := postForm(t, "/todos", url.Values{
		"title": {"Buy milk"}, "priority": {"high"}, "due_date": {"2030-01-15"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303", rec.Code)
	}
	todos, err := store.ListTodos(ctx, testPool)
	if err != nil || len(todos) != 1 {
		t.Fatalf("after create: %d todos, err %v", len(todos), err)
	}
	id := todos[0].ID
	if todos[0].Title != "Buy milk" || todos[0].Priority != "high" {
		t.Errorf("after create: %+v", todos[0])
	}

	rec = postForm(t, fmt.Sprintf("/todos/%d", id), url.Values{
		"title": {"Buy oat milk"}, "priority": {"low"}, "due_date": {""}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303", rec.Code)
	}
	todos, _ = store.ListTodos(ctx, testPool)
	if todos[0].Title != "Buy oat milk" || todos[0].Priority != "low" || todos[0].DueDate != nil {
		t.Errorf("after update: %+v", todos[0])
	}

	rec = postForm(t, fmt.Sprintf("/todos/%d/delete", id), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	todos, _ = store.ListTodos(ctx, testPool)
	if len(todos) != 0 {
		t.Errorf("after delete: %d todos, want 0", len(todos))
	}
}

// Invalid submissions redirect back to the index with an error and write
// nothing (the ?error= PRG flow, same as the links forms).
func TestTodoValidationRedirects(t *testing.T) {
	resetTodos(t)

	bad := []url.Values{
		{"title": {""}, "priority": {"high"}},
		{"title": {"   "}, "priority": {"high"}},
		{"title": {strings.Repeat("x", 101)}, "priority": {"high"}},
		{"title": {"Good"}, "priority": {"urgent"}},
		{"title": {"Good"}, "priority": {"high"}, "due_date": {"not-a-date"}},
	}
	for i, form := range bad {
		rec := postForm(t, "/todos", form)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("bad case %d: create = %d, want 303", i, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Location"), "error=") {
			t.Errorf("bad case %d: Location %q does not carry an error", i, rec.Header().Get("Location"))
		}
	}
	todos, _ := store.ListTodos(context.Background(), testPool)
	if len(todos) != 0 {
		t.Errorf("validation wrote rows: %d todos, want 0", len(todos))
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

func TestTodoFormRedirectTargets(t *testing.T) {
	resetTodos(t)
	bad := url.Values{"title": {"  "}, "priority": {"high"}}
	good := url.Values{"title": {"Buy milk"}, "priority": {"high"}}

	checkRedirect(t, "rejected create", postForm(t, "/todos", bad), true)
	checkRedirect(t, "stored create", postForm(t, "/todos", good), false)
	todos, err := store.ListTodos(context.Background(), testPool)
	if err != nil || len(todos) != 1 {
		t.Fatalf("after create: %d todos, err %v", len(todos), err)
	}
	path := fmt.Sprintf("/todos/%d", todos[0].ID)
	checkRedirect(t, "rejected update", postForm(t, path, bad), true)
	checkRedirect(t, "stored update", postForm(t, path, good), false)
}

// --- done toggle ---------------------------------------------------------------

func TestTodoDoneToggle(t *testing.T) {
	resetTodos(t)
	ctx := context.Background()

	td, err := store.CreateTodo(ctx, testPool, "Buy milk", "medium", "")
	if err != nil {
		t.Fatal(err)
	}

	// The form carries the explicit target state, so both directions work
	// and a repeated submit is idempotent (no blind flip).
	rec := postForm(t, fmt.Sprintf("/todos/%d/done", td.ID), url.Values{"done": {"true"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("done = %d, want 303", rec.Code)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if !todos[0].Done {
		t.Error("todo not done after done=true")
	}
	rec = postForm(t, fmt.Sprintf("/todos/%d/done", td.ID), url.Values{"done": {"true"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("done again = %d, want 303", rec.Code)
	}
	todos, _ = store.ListTodos(ctx, testPool)
	if !todos[0].Done {
		t.Error("repeat done=true flipped the state back")
	}
	rec = postForm(t, fmt.Sprintf("/todos/%d/done", td.ID), url.Values{"done": {"false"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("undone = %d, want 303", rec.Code)
	}
	todos, _ = store.ListTodos(ctx, testPool)
	if todos[0].Done {
		t.Error("todo still done after done=false")
	}

	// A missing or garbage done field is a 400, not a silent flip.
	rec = postForm(t, fmt.Sprintf("/todos/%d/done", td.ID), nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("done without a target = %d, want 400", rec.Code)
	}
}

// --- reorder -------------------------------------------------------------------

func TestTodoOrder(t *testing.T) {
	resetTodos(t)
	ctx := context.Background()

	var ids []int64
	for _, name := range []string{"A", "B", "C"} {
		td, err := store.CreateTodo(ctx, testPool, name, "medium", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, td.ID)
	}

	// Reverse the order: positions match the ids, starting at 0.
	rec := postJSON(t, "/api/todos/order", map[string]any{"ids": []int64{ids[2], ids[1], ids[0]}})
	if rec.Code != http.StatusOK {
		t.Fatalf("order = %d, want 200: %s", rec.Code, rec.Body)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if len(todos) != 3 {
		t.Fatalf("got %d todos", len(todos))
	}
	for i, want := range []int64{ids[2], ids[1], ids[0]} {
		if todos[i].ID != want || todos[i].Position != i {
			t.Errorf("position %d: id %d pos %d, want id %d pos %d",
				i, todos[i].ID, todos[i].Position, want, i)
		}
	}
}

func TestTodoOrderUnknownIDChangesNothing(t *testing.T) {
	resetTodos(t)
	ctx := context.Background()

	a, err := store.CreateTodo(ctx, testPool, "A", "medium", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.CreateTodo(ctx, testPool, "B", "medium", "")
	if err != nil {
		t.Fatal(err)
	}

	rec := postJSON(t, "/api/todos/order", map[string]any{"ids": []int64{b.ID, 999999, a.ID}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("order with unknown id = %d, want 400: %s", rec.Code, rec.Body)
	}
	todos, _ := store.ListTodos(ctx, testPool)
	if todos[0].ID != a.ID || todos[0].Position != 0 || todos[1].ID != b.ID || todos[1].Position != 1 {
		t.Errorf("positions changed despite failed reorder: %+v", todos)
	}
}

// --- cross-origin protection ------------------------------------------------------

func TestCrossOriginPOSTForbidden(t *testing.T) {
	resetTodos(t)

	paths := []string{"/todos", "/todos/1", "/todos/1/delete", "/todos/1/done",
		"/api/todos/order"}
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

// "Today" is the calendar day of the configured timezone, not of the process
// (UTC in the container). At any moment at least one of these two zones is on
// another date than the process, so the test does not depend on when it runs.
// The Etc names have inverted signs: Etc/GMT-14 is UTC+14.
func TestPanelDataTodayInConfiguredTimezone(t *testing.T) {
	ctx := context.Background()
	for _, zone := range []string{"Etc/GMT-14", "Etc/GMT+12"} {
		t.Run(zone, func(t *testing.T) {
			resetTodos(t)
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatalf("load %s: %v", zone, err)
			}
			now := time.Now().In(loc)
			for offset, title := range []string{"today", "tomorrow"} {
				due := now.AddDate(0, 0, offset).Format("2006-01-02")
				if _, err := store.CreateTodo(ctx, testPool, title, "medium", due); err != nil {
					t.Fatal(err)
				}
			}

			p, err := PanelData(ctx, testPool, &config.Config{Timezone: zone})
			if err != nil {
				t.Fatalf("PanelData: %v", err)
			}
			if len(p.Active) != 2 {
				t.Fatalf("got %d active todos, want 2", len(p.Active))
			}
			for i, want := range []string{"red", "yellow"} {
				if got := p.Active[i]; got.Urgency != want {
					t.Errorf("due %s: urgency = %q, want %q", got.Title, got.Urgency, want)
				}
			}
		})
	}
}

// A bad timezone must not hide the todos.
func TestPanelDataBadTimezoneKeepsTodos(t *testing.T) {
	resetTodos(t)
	ctx := context.Background()
	if _, err := store.CreateTodo(ctx, testPool, "still here", "medium", ""); err != nil {
		t.Fatal(err)
	}
	p, err := PanelData(ctx, testPool, &config.Config{Timezone: "No/Such_Zone"})
	if err != nil {
		t.Fatalf("PanelData: %v", err)
	}
	if len(p.Active) != 1 {
		t.Errorf("got %d active todos, want 1", len(p.Active))
	}
}
