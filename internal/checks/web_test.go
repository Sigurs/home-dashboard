package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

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
	// Durations of zero or less are named in the message.
	for _, d := range [][2]string{{"interval", "0s"}, {"interval", "0"}, {"interval", "-5s"},
		{"timeout", "0s"}, {"timeout", "0"}, {"timeout", "-1s"}} {
		rec := postForm(t, "/checks", url.Values{
			"name": {"bad"}, "type": {"tcp"}, "target": {"ok.example.com:80"}, d[0]: {d[1]}})
		checkRedirect(t, d[0]+" "+d[1], rec, true)
		want := url.QueryEscape(fmt.Sprintf("%s %q: must be greater than 0", d[0], d[1]))
		if loc := rec.Header().Get("Location"); !strings.Contains(loc, want) {
			t.Errorf("%s %s: Location %q, want it to contain %q", d[0], d[1], loc, want)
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

func TestCheckFormRedirectTargets(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	bad := url.Values{"name": {"Web"}, "type": {"http"}, "target": {"172.20.1.1:80"}}
	good := url.Values{"name": {"Web"}, "type": {"http"}, "target": {"http://172.20.1.1:80"}}

	checkRedirect(t, "rejected create", postForm(t, "/checks", bad), true)
	checkRedirect(t, "stored create", postForm(t, "/checks", good), false)
	checks, err := store.ListChecks(context.Background(), testPool)
	if err != nil || len(checks) != 1 {
		t.Fatalf("after create: %d checks, err %v", len(checks), err)
	}
	path := fmt.Sprintf("/checks/%d", checks[0].ID)
	checkRedirect(t, "rejected update", postForm(t, path, bad), true)
	checkRedirect(t, "stored update", postForm(t, path, good), false)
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

// --- test API -------------------------------------------------------------------

type testAnswer struct {
	Status    string `json:"status"`
	LatencyMS *int   `json:"latency_ms"`
	Detail    string `json:"detail"`
	Error     string `json:"error"`
}

// testCheck posts a check form to the test route; extra are field, value pairs.
func testCheck(t *testing.T, typ, target string, extra ...string) (int, testAnswer) {
	t.Helper()
	form := url.Values{"name": {"probe"}, "type": {typ}, "target": {target}}
	for i := 0; i < len(extra); i += 2 {
		form.Set(extra[i], extra[i+1])
	}
	rec := postForm(t, "/api/checks/test", form)
	var a testAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatalf("answer %q: %v", rec.Body, err)
	}
	return rec.Code, a
}

// hangingServer accepts requests and answers none of them until the test ends
// or the client gives up; started gets a value per request.
func hangingServer(t *testing.T) (target string, started chan struct{}) {
	t.Helper()
	started = make(chan struct{}, 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv.URL, started
}

// lineServer sends line to every TCP client and keeps the connection open.
func lineServer(t *testing.T, line string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			io.WriteString(conn, line)
			go func() { // until the client closes
				io.Copy(io.Discard, conn)
				conn.Close()
			}()
		}
	}()
	return ln.Addr().String()
}

func shortenTests(t *testing.T, d time.Duration) {
	t.Helper()
	old := maxTestTimeout
	maxTestTimeout = d
	t.Cleanup(func() { maxTestTimeout = old })
}

func TestCheckTestResult(t *testing.T) {
	requireDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "secret body")
	}))
	target := srv.URL
	rec := postForm(t, "/api/checks/test", url.Values{"name": {"  "}, "type": {"http"}, "target": {target}})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("up: %d %s, want 200 without the response body", rec.Code, rec.Body)
	}
	// An empty name is fine, and so is one that is taken.
	code, a := testCheck(t, "http", target, "name", "")
	if code != http.StatusOK || a.Status != "up" || a.LatencyMS == nil || a.Detail != "200 OK" {
		t.Errorf("up: %d %+v", code, a)
	}
	srv.Close()
	code, a = testCheck(t, "http", target)
	if code != http.StatusOK || a.Status != "down" || !strings.Contains(a.Detail, "refused") {
		t.Errorf("closed port: %d %+v, want down", code, a)
	}
}

func TestCheckTestInvalid(t *testing.T) {
	requireDB(t)
	hanging, started := hangingServer(t)
	shortenTests(t, 100*time.Millisecond) // only matters if a request is sent
	for _, c := range []struct{ typ, target, field, value, want string }{
		{"http", "172.20.1.1:80", "group", "", `http target "172.20.1.1:80": must be an http or https URL`},
		{"tcp", "127.0.0.1:1", "timeout", "soon", `timeout "soon": must be a duration`},
		{"http", "http://127.0.0.1:1", "expect_status", "abc", `expect_status must be a number, got "abc"`},
		{"http", hanging, "interval", "0s", `interval "0s": must be greater than 0`},
		{"http", hanging, "interval", "-5s", `interval "-5s": must be greater than 0`},
		{"http", hanging, "timeout", "0s", `timeout "0s": must be greater than 0`},
		{"http", hanging, "timeout", "-1s", `timeout "-1s": must be greater than 0`},
	} {
		code, a := testCheck(t, c.typ, c.target, c.field, c.value)
		if code != http.StatusBadRequest || !strings.Contains(a.Error, c.want) {
			t.Errorf("%+v: %d %+v", c, code, a)
		}
	}
	if n := len(started); n != 0 {
		t.Errorf("the target got %d requests, want none", n)
	}
}

func TestCheckTestStoresNothing(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	ctx := context.Background()
	if _, err := store.CreateCheck(ctx, testPool, store.Check{Name: "probe", Type: "tcp", Target: "db:5432"}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertCheckResult(ctx, testPool, store.CheckResult{Name: "probe", CheckedAt: time.Now(), OK: true}); err != nil {
		t.Fatal(err)
	}
	rows := func() (s string) {
		t.Helper()
		if err := testPool.QueryRow(ctx, `SELECT concat((SELECT json_agg(c ORDER BY id) FROM checks c),
			(SELECT json_agg(r ORDER BY check_name, checked_at) FROM check_results r))`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := rows()
	drainReload(t)

	agent, packets := silentAgent(t)
	target := lineServer(t, "SSH-2.0-test\r\n")
	if code, a := testCheck(t, "ssh", target, "snmp_enabled", "on", "snmp_host", agent); code != http.StatusOK || a.Status != "up" {
		t.Errorf("valid test: %d %+v", code, a)
	}
	if code, _ := testCheck(t, "ssh", "nohost"); code != http.StatusBadRequest {
		t.Errorf("invalid test = %d, want 400", code)
	}

	if after := rows(); after != before {
		t.Errorf("rows changed from %s to %s", before, after)
	}
	select {
	case <-reload:
		t.Error("a test signalled the reconciler")
	default:
	}
	if n := packets(); n != 0 {
		t.Errorf("the SNMP host got %d packets, want 0", n)
	}
}

func TestCheckTestTimeLimit(t *testing.T) {
	requireDB(t)
	shortenTests(t, 100*time.Millisecond)
	hanging, _ := hangingServer(t)
	for typ, target := range map[string]string{"http": hanging, "ssh": lineServer(t, "")} {
		start := time.Now()
		code, a := testCheck(t, typ, target, "timeout", "10m")
		if code != http.StatusOK || a.Status != "down" || !strings.HasSuffix(a.Detail, "(tests stop after 100ms)") {
			t.Errorf("%s: %d %+v, want down with the limit", typ, code, a)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s: took %v", typ, d)
		}
	}
}

func TestCheckTestSlots(t *testing.T) {
	requireDB(t)
	hanging, started := hangingServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{}, maxTests)
	for range maxTests {
		form := url.Values{"type": {"http"}, "target": {hanging}, "timeout": {"9s"}}
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/checks/test", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://example.com")
		go func() {
			testMux.ServeHTTP(httptest.NewRecorder(), req)
			done <- struct{}{}
		}()
	}
	wait := func(c chan struct{}, what string) {
		t.Helper()
		for range maxTests {
			select {
			case <-c:
			case <-time.After(3 * time.Second): // well below the 9 s timeout
				t.Fatalf("the tests did not %s", what)
			}
		}
	}
	wait(started, "start")
	free := lineServer(t, "")
	if code, a := testCheck(t, "tcp", free); code != http.StatusTooManyRequests || a.Error == "" {
		t.Errorf("test number %d: %d %+v, want 429", maxTests+1, code, a)
	}
	cancel() // the clients disconnect, which ends their tests early
	wait(done, "end when the client disconnected")
	if code, a := testCheck(t, "tcp", free); code != http.StatusOK || a.Status != "up" {
		t.Errorf("after the tests ended: %d %+v, want 200", code, a)
	}
}

func TestCheckTestCutsDetail(t *testing.T) {
	requireDB(t)
	_, a := testCheck(t, "ssh", lineServer(t, strings.Repeat("ä", 500)+"\n"))
	if n := len([]rune(a.Detail)); n != maxTestDetail || !strings.HasPrefix(a.Detail, "no SSH banner: ä") {
		t.Errorf("detail has %d characters, want %d: %q", n, maxTestDetail, a.Detail)
	}
}

// --- cross-origin protection ------------------------------------------------------

func TestCheckCrossOriginPOSTForbidden(t *testing.T) {
	requireDB(t)
	resetChecks(t)

	paths := []string{"/checks", "/checks/1", "/checks/1/delete", "/api/checks/order", "/api/checks/test"}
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
