package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sigurs/home-dashboard/internal/store"
)

// Handler tests for the check-management routes (web.go), mirroring the
// internal/todos pattern: same-origin posts through the shared testMux,
// throwaway database from TestMain in db_test.go.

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

// drainReload empties the signal channel so a test can assert its own
// mutation signalled the reconciler.
func drainReload(t *testing.T) {
	t.Helper()
	for {
		select {
		case <-reload:
		default:
			return
		}
	}
}

func mustReceiveSignal(t *testing.T) {
	t.Helper()
	select {
	case <-reload:
	default:
		t.Error("mutation did not send the reconciler a reload signal")
	}
}

func TestCheckHandlerCRUD(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	drainReload(t)
	ctx := context.Background()

	rec := postForm(t, "/checks", url.Values{
		"name": {"Dashboard"}, "type": {"http"}, "target": {"https://home.lan"},
		"interval": {"60s"}, "timeout": {"3s"}, "expect_status": {"204"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303", rec.Code)
	}
	mustReceiveSignal(t)
	checks, err := store.ListChecks(ctx, testPool)
	if err != nil || len(checks) != 1 {
		t.Fatalf("after create: %d checks, err %v", len(checks), err)
	}
	id := checks[0].ID
	if checks[0].Name != "Dashboard" || checks[0].Target != "https://home.lan" ||
		checks[0].Interval != "60s" || checks[0].Timeout != "3s" || checks[0].ExpectStatus != 204 {
		t.Errorf("after create: %+v", checks[0])
	}

	rec = postForm(t, fmt.Sprintf("/checks/%d", id), url.Values{
		"name": {"Home"}, "type": {"http"}, "target": {"https://home2.lan"},
		"group": {"infra"}, "interval": {"30s"}, "timeout": {"5s"},
		"tls_skip_verify": {"on"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303", rec.Code)
	}
	mustReceiveSignal(t)
	checks, _ = store.ListChecks(ctx, testPool)
	if checks[0].Name != "Home" || checks[0].Group != "infra" || !checks[0].TLSSkipVerify {
		t.Errorf("after update: %+v", checks[0])
	}

	rec = postForm(t, fmt.Sprintf("/checks/%d/delete", id), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
	mustReceiveSignal(t)
	checks, _ = store.ListChecks(ctx, testPool)
	if len(checks) != 0 {
		t.Errorf("after delete: %d checks, want 0", len(checks))
	}

	// A non-numeric id is a 400, not a redirect.
	if rec := postForm(t, "/checks/not-a-number", url.Values{"name": {"x"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("update with a bad id = %d, want 400", rec.Code)
	}
}

// Invalid submissions redirect back to the index with an error and write
// nothing (the ?error= PRG flow, same as the links and todos forms).
func TestCheckHandlerValidationRedirects(t *testing.T) {
	requireDB(t)
	resetChecks(t)

	// A valid check first, so the duplicate-name case has something to hit.
	if rec := postForm(t, "/checks", url.Values{
		"name": {"web"}, "type": {"http"}, "target": {"https://web.example.com"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("seed create = %d, want 303", rec.Code)
	}
	drainReload(t) // the seed's own signal must not count as a reject signal
	bad := []url.Values{
		{"name": {""}, "type": {"http"}, "target": {"https://ok.example.com"}},
		{"name": {"web"}, "type": {"http"}, "target": {"https://dupe.example.com"}}, // duplicate
		{"name": {"bad"}, "type": {"http"}, "target": {"javascript:alert(1)"}},
		{"name": {"bad"}, "type": {"tcp"}, "target": {"192.168.88.1"}}, // bare host
		{"name": {"bad"}, "type": {"http"}, "target": {"https://ok.example.com"}, "interval": {"soon"}},
		{"name": {"bad"}, "type": {"http"}, "target": {"https://ok.example.com"}, "expect_status": {"99"}},
		{"name": {"bad"}, "type": {"http"}, "target": {"https://ok.example.com"}, "expect_status": {"abc"}},
	}
	for i, form := range bad {
		rec := postForm(t, "/checks", form)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("bad case %d: create = %d, want 303", i, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Location"), "error=") {
			t.Errorf("bad case %d: Location %q does not carry an error", i, rec.Header().Get("Location"))
		}
	}
	checks, _ := store.ListChecks(context.Background(), testPool)
	if len(checks) != 1 || checks[0].Name != "web" {
		t.Errorf("validation wrote rows: %+v", checks)
	}
	// None of the rejected posts signalled the reconciler.
	select {
	case <-reload:
		t.Error("a rejected create still signalled the reconciler")
	default:
	}
}

// --- reorder -------------------------------------------------------------------

func TestCheckOrder(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	drainReload(t)
	ctx := context.Background()

	var ids []int64
	for _, name := range []string{"A", "B", "C"} {
		c, err := store.CreateCheck(ctx, testPool, store.Check{
			Name: name, Type: "http", Target: "https://a.example.com"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}

	// Reverse the order: positions match the ids, starting at 0.
	rec := postJSON(t, "/api/checks/order", map[string]any{"ids": []int64{ids[2], ids[1], ids[0]}})
	if rec.Code != http.StatusOK {
		t.Fatalf("order = %d, want 200: %s", rec.Code, rec.Body)
	}
	mustReceiveSignal(t)
	checks, _ := store.ListChecks(ctx, testPool)
	if len(checks) != 3 {
		t.Fatalf("got %d checks", len(checks))
	}
	for i, want := range []int64{ids[2], ids[1], ids[0]} {
		if checks[i].ID != want || checks[i].Position != i {
			t.Errorf("position %d: id %d pos %d, want id %d pos %d",
				i, checks[i].ID, checks[i].Position, want, i)
		}
	}
}

func TestCheckOrderUnknownIDChangesNothing(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()

	a, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "A", Type: "http", Target: "https://a.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.CreateCheck(ctx, testPool, store.Check{
		Name: "B", Type: "http", Target: "https://b.example.com"})
	if err != nil {
		t.Fatal(err)
	}

	rec := postJSON(t, "/api/checks/order", map[string]any{"ids": []int64{b.ID, 999999, a.ID}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("order with unknown id = %d, want 400: %s", rec.Code, rec.Body)
	}
	checks, _ := store.ListChecks(ctx, testPool)
	if checks[0].ID != a.ID || checks[0].Position != 0 || checks[1].ID != b.ID || checks[1].Position != 1 {
		t.Errorf("positions changed despite failed reorder: %+v", checks)
	}
}

// --- cross-origin protection ------------------------------------------------------

func TestCheckCrossOriginPOSTForbidden(t *testing.T) {
	requireDB(t)
	resetChecks(t)

	paths := []string{"/checks", "/checks/1", "/checks/1/delete", "/api/checks/order"}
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
	checks, _ := store.ListChecks(context.Background(), testPool)
	if len(checks) != 0 {
		t.Errorf("cross-origin POST stored %d checks, want 0", len(checks))
	}
}
