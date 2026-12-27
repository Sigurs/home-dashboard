package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
	"github.com/sigurs/home-dashboard/web"
)

const testToken = "dummy-github-token"

// newPoller builds a poller for one account against handler.
func newPoller(t *testing.T, handler http.HandlerFunc) *Poller {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewPoller(config.GitHub{Token: testToken, Accounts: []string{"o"}, APIURL: srv.URL, PollInterval: "2m"})
}

// answer builds the answer of a search query: both searches of the account
// return the given entries.
func answer(count int, entries ...string) string {
	s := fmt.Sprintf(`{"issueCount":%d,"nodes":[%s]}`, count, strings.Join(entries, ","))
	return `{"data":{"s0":` + s + `,"s1":` + s + `}}`
}

func entry(number int) string {
	return strings.NewReplacer("/pull/1", fmt.Sprintf("/pull/%d", number),
		`"number":1,`, fmt.Sprintf(`"number":%d,`, number)).Replace(goodPull)
}

// github answers the search with search and says that every check passed.
func github(search string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/graphql":
			io.WriteString(w, search)
		case strings.HasSuffix(r.URL.Path, "/actions/runs"):
			io.WriteString(w, `{"total_count":1,"workflow_runs":[{"id":1,"workflow_id":1,"status":"completed","conclusion":"success"}]}`)
		default:
			io.WriteString(w, `{"total_count":0,"state":"pending"}`)
		}
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func render(t *testing.T, panel Panel) string {
	t.Helper()
	tmpl := template.Must(template.New("").ParseFS(web.FS, "templates/prs.html"))
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "prs", map[string]any{"PRs": panel}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// --- against the shared fixtures ---------------------------------------------

func TestPanelFromFixtures(t *testing.T) {
	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)
	p := NewPoller(config.GitHub{Token: testToken, Accounts: []string{"octo-home", "octo-agent"},
		APIURL: srv.URL, PollInterval: "2m"})
	logs := captureLog(t)
	p.PollOnce(context.Background())
	panel := p.PanelData()

	if panel.Error != "" || panel.Message != "" || len(panel.Notes) != 0 {
		t.Fatalf("panel = %q %q %q", panel.Error, panel.Message, panel.Notes)
	}
	// Every status occurs, in the order of the spec, and nothing is listed
	// twice.
	var order []string
	urls := map[string]bool{}
	marks := map[string]string{} // icon → status
	for _, r := range panel.Rows {
		if urls[r.URL] {
			t.Errorf("%s is listed twice", r.URL)
		}
		urls[r.URL] = true
		if s, ok := marks[r.Mark]; r.Mark == "" || ok && s != r.Status {
			t.Errorf("%q and %q have the same icon %q", r.Status, s, r.Mark)
		}
		marks[r.Mark] = r.Status
		if len(order) == 0 || order[len(order)-1] != r.Status {
			order = append(order, r.Status)
		}
	}
	want := "ready, blocked, checks failing, conflicts, changes requested, status unknown, checks running, draft"
	if got := strings.Join(order, ", "); got != want {
		t.Errorf("order = %s\nwant    %s", got, want)
	}
	if !urls["https://github.com/octo-friend/weather-lib/pull/2718"] {
		t.Error("the pull request in someone else's repository is missing")
	}

	html := render(t, panel)
	for _, s := range order {
		if !strings.Contains(html, `role="img" aria-label="`+s+`" title="`+s+`: `) {
			t.Errorf("the icon of %q does not name its status", s)
		}
	}
	for _, want := range []string{
		"dependabot", "it has no checks", "octo-agent · 3h<",
		"&lt;img src=x onerror=alert(1)&gt;",
		`<a href="https://github.com/octo-home/family-budget/pull/7" target="_blank" rel="noopener">#7</a>`,
		`<a href="https://github.com/octo-friend/weather-lib/pull/2718" target="_blank" rel="noopener">#2718 `,
		`aria-label="Show private pull request #7"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	for _, bad := range []string{"<img", "<form", "<button", "<input", `title="Import`, `label="Import`} {
		if strings.Contains(html, bad) {
			t.Errorf("the page contains %q", bad)
		}
	}
	// The private title appears once, inside the blurred element.
	if n := strings.Count(html, "Import the bank statements"); n != 1 {
		t.Errorf("the private title appears %d times", n)
	}
	secret := html[strings.Index(html, `data-reveal="https://github.com/octo-home/family-budget/pull/7"`):]
	if i := strings.Index(secret, "Import the bank statements"); i < 0 || i > strings.Index(secret, "</li>") {
		t.Error("the private title is not in the blurred element")
	}

	// One line per cycle, without titles, repository names or the token.
	line := logs.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, `"ok":true`) {
		t.Errorf("log = %q, want one successful line", line)
	}
	for _, bad := range []string{testToken, "family-budget", "octo-home", "bank statements"} {
		if strings.Contains(line, bad) {
			t.Errorf("the log contains %q", bad)
		}
	}
}

// --- the client ----------------------------------------------------------------

func TestSearchRequest(t *testing.T) {
	p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("%s without the token", r.Method)
		}
		var body struct {
			Query     string
			Variables map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if !strings.HasSuffix(body.Variables["q0"], " user:o") || !strings.HasSuffix(body.Variables["q1"], " author:o") {
			t.Errorf("variables = %v", body.Variables)
		}
		if !strings.HasPrefix(body.Query, "query(") || strings.Contains(body.Query, "mutation") {
			t.Errorf("not a query: %s", body.Query)
		}
		io.WriteString(w, answer(0))
	})
	p.PollOnce(context.Background())
	if got := p.PanelData().Message; got != "No open pull requests." {
		t.Errorf("message = %q", got)
	}
}

func TestUnreadableEntries(t *testing.T) {
	bad := func(address string) string {
		return strings.Replace(entry(9), "https://github.com/o/r/pull/9", address, 1)
	}
	tests := []struct {
		name, entry string
	}{
		{"null", "null"},
		{"empty", "{}"},
		{"script", bad("javascript:alert(1)")},
		{"other host", bad("https://github.com.evil.example/x")},
		{"http", bad("http://github.com/o/r/pull/9")},
		{"user info", bad("https://github.com@evil.example/x")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The bad entry is in one search only, so it counts once.
			good := entry(1) + "," + entry(2) + "," + entry(3)
			p := newPoller(t, github(`{"data":{"s0":{"issueCount":4,"nodes":[`+good+","+tt.entry+`]},"s1":{"issueCount":0,"nodes":[]}},
				"errors":[{"type":"FORBIDDEN","message":"secret text"}]}`))
			logs := captureLog(t)
			p.PollOnce(context.Background())
			panel := p.PanelData()
			html := render(t, panel)
			if len(panel.Rows) != 3 || !strings.Contains(html, "1 pull request could not be read.") {
				t.Errorf("%d rows, notes %q", len(panel.Rows), panel.Notes)
			}
			if strings.Contains(html, "evil") || strings.Contains(html, "javascript") {
				t.Error("the page contains the unsafe address")
			}
			if s := logs.String(); !strings.Contains(s, "FORBIDDEN") || strings.Contains(s, "secret text") {
				t.Errorf("log = %s", s)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	// More open than GitHub returned.
	p := newPoller(t, github(answer(51, entry(1))))
	p.PollOnce(context.Background())
	if html := render(t, p.PanelData()); !strings.Contains(html, "Not all open pull requests are shown.") {
		t.Error("no note although GitHub has more")
	}

	// More returned than shown: the most recently updated stay.
	var entries []string
	now := time.Now().UTC()
	for i := 1; i <= maxPulls+5; i++ {
		updated := now.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339)
		entries = append(entries, strings.Replace(entry(i), "{", `{"updatedAt":"`+updated+`",`, 1))
	}
	p = newPoller(t, github(answer(len(entries), entries...)))
	p.PollOnce(context.Background())
	panel := p.PanelData()
	if len(panel.Rows) != maxPulls || panel.Rows[0].Number != 1 || panel.Rows[maxPulls-1].Number != maxPulls {
		t.Errorf("got %d rows", len(panel.Rows))
	}
	if len(panel.Notes) != 1 {
		t.Errorf("notes = %q", panel.Notes)
	}
}

func TestCheckFailureAffectsOneRow(t *testing.T) {
	for _, broken := range []string{"/actions/runs", "/status"} {
		other := strings.Replace(entry(2), `"o/r"`, `"o/broken"`, 1)
		ok := github(answer(2, entry(1), other))
		p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/repos/o/broken/") && strings.HasSuffix(r.URL.Path, broken) {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			ok(w, r)
		})
		p.PollOnce(context.Background())
		panel := p.PanelData()
		if panel.Error != "" || len(panel.Rows) != 2 {
			t.Fatalf("%s: error %q, %d rows", broken, panel.Error, len(panel.Rows))
		}
		if panel.Rows[0].Status != "ready" || panel.Rows[1].Status != "status unknown" {
			t.Errorf("%s: %q, %q", broken, panel.Rows[0].Status, panel.Rows[1].Status)
		}
	}
}

func TestChecksOnlyWhenNeeded(t *testing.T) {
	draft := strings.Replace(entry(1), `"isDraft":false`, `"isDraft":true`, 1)
	conflict := strings.Replace(entry(2), `"MERGEABLE"`, `"CONFLICTING"`, 1)
	// A name or commit that does not fit into a path is never requested.
	weird := strings.Replace(entry(3), `"o/r"`, `"o/../../user"`, 1)
	dots := strings.Replace(entry(4), `"o/r"`, `"o/.."`, 1)
	p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		github(answer(4, draft, conflict, weird, dots))(w, r)
	})
	p.PollOnce(context.Background())
	if n := len(p.PanelData().Rows); n != 4 {
		t.Errorf("got %d rows, want 4", n)
	}
}

// --- failures -------------------------------------------------------------------

func TestFailureKeepsLastResult(t *testing.T) {
	fail := func(status int, header map[string]string, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(status)
			io.WriteString(w, body)
		}
	}
	reset := map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(time.Now().Add(10 * time.Minute).Unix())}
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
		pause   time.Duration
	}{
		{"token", fail(401, nil, "Bad credentials"), errTextToken, 0},
		{"refused", fail(403, nil, "no"), errTextRefused, 0},
		{"primary limit", fail(403, reset, "no"), errTextRateLimit, 10 * time.Minute},
		{"secondary limit", fail(403, map[string]string{"Retry-After": "600"}, "no"), errTextRateLimit, 10 * time.Minute},
		{"limit without a time", fail(429, nil, "no"), errTextRateLimit, time.Minute},
		{"limit as a query error", fail(200, reset, `{"errors":[{"type":"RATE_LIMITED"}]}`), errTextRateLimit, 10 * time.Minute},
		{"server error", fail(502, nil, "bad gateway"), errTextAnswer, 0},
		{"not JSON", fail(200, nil, "<html>"), errTextAnswer, 0},
		{"no data", fail(200, nil, `{"errors":[{"type":"X"}]}`), errTextAnswer, 0},
		{"missing search", fail(200, nil, `{"data":{"s0":{"issueCount":1,"nodes":[`+entry(5)+`]},"s1":null}}`), errTextAnswer, 0},
		{"oversized", fail(200, nil, `{"x":"`+strings.Repeat("a", maxResponseBytes)+`"}`), errTextAnswer, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var handler atomic.Value
			handler.Store(github(answer(1, entry(1))))
			var requests atomic.Int32
			p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				handler.Load().(http.HandlerFunc)(w, r)
			})
			ctx := context.Background()
			p.PollOnce(ctx)
			p.mu.Lock()
			p.lastOK = p.lastOK.Add(-12 * time.Minute)
			p.mu.Unlock()

			handler.Store(tt.handler)
			logs := captureLog(t)
			p.PollOnce(ctx)
			panel := p.PanelData()
			if len(panel.Rows) != 1 || panel.Rows[0].Number != 1 {
				t.Errorf("the last result is gone: %+v", panel.Rows)
			}
			if want := "Update failed: " + tt.want + ". Last updated 12m ago."; panel.Error != want {
				t.Errorf("error = %q, want %q", panel.Error, want)
			}
			if s := logs.String() + render(t, panel); strings.Contains(s, testToken) {
				t.Error("the log or page contains the token")
			}
			if s := logs.String(); strings.Count(s, "\n") != 1 || !strings.Contains(s, `"ok":false`) || strings.Contains(s, "o/r") {
				t.Errorf("log = %q", s)
			}

			// The next cycle: silent during a pause, otherwise a success
			// that removes the note.
			handler.Store(github(answer(1, entry(1))))
			before := requests.Load()
			p.PollOnce(ctx)
			if tt.pause > 0 {
				if requests.Load() != before {
					t.Error("a request was sent during the pause")
				}
				if left := time.Until(p.pausedUntil); left < tt.pause-5*time.Second || left > tt.pause+5*time.Second {
					t.Errorf("pause = %v, want %v", left, tt.pause)
				}
				p.pausedUntil = time.Now()
				p.PollOnce(ctx)
			}
			if got := p.PanelData().Error; got != "" {
				t.Errorf("error after a success = %q", got)
			}
		})
	}
}

func TestRateLimitDuringChecks(t *testing.T) {
	var checks atomic.Int32
	p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graphql" {
			io.WriteString(w, answer(2, entry(1), entry(2)))
			return
		}
		checks.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	p.PollOnce(context.Background())
	panel := p.PanelData()
	if checks.Load() != 1 {
		t.Errorf("%d check requests after the limit was reported, want 1", checks.Load())
	}
	if len(panel.Rows) != 2 || panel.Rows[0].Status != "status unknown" || !strings.Contains(panel.Error, errTextRateLimit) {
		t.Errorf("panel = %+v", panel)
	}
}

func TestNoRedirect(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(target.Close)
	p := newPoller(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})
	p.PollOnce(context.Background())
	if hits.Load() != 0 {
		t.Error("the redirect was followed")
	}
	if got := p.PanelData().Error; got != errTextAnswer+"." {
		t.Errorf("error = %q", got)
	}
}

func TestHangingServer(t *testing.T) {
	release := make(chan struct{})
	p := newPoller(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) }) // runs before the server is closed
	if p.cli.http.Timeout != requestTimeout {
		t.Errorf("timeout = %v", p.cli.http.Timeout)
	}
	p.cli.http.Timeout = 50 * time.Millisecond
	p.PollOnce(context.Background())
	if got := p.PanelData().Error; got != errTextUnreachable+"." {
		t.Errorf("error = %q", got)
	}
}

// --- manual refresh -----------------------------------------------------------------

// endGap makes the last poll old enough for a manual refresh.
func endGap(p *Poller) { p.lastEnd = p.lastEnd.Add(-manualGap) }

func TestRefreshJoinsRunningPoll(t *testing.T) {
	var searches atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	p := newPoller(t, func(w http.ResponseWriter, _ *http.Request) {
		if searches.Add(1) == 1 {
			close(started)
		}
		<-release
		io.WriteString(w, answer(0))
	})
	ctx := context.Background()
	go p.cycle(ctx, 0) // a regular poll
	<-started

	const callers = 5
	returned := make(chan string, callers)
	for range callers {
		go func() {
			p.Refresh(ctx)
			returned <- p.PanelData().Message
		}()
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(returned); n != 0 {
		t.Errorf("%d calls returned during the poll", n)
	}
	close(release)
	for range callers {
		if got := <-returned; got != "No open pull requests." {
			t.Errorf("message after the refresh = %q", got)
		}
	}
	if n := searches.Load(); n != 1 {
		t.Errorf("%d searches, want 1", n)
	}
}

func TestRefreshGap(t *testing.T) {
	var searches atomic.Int32
	p := newPoller(t, func(w http.ResponseWriter, _ *http.Request) {
		searches.Add(1)
		io.WriteString(w, answer(0))
	})
	ctx := context.Background()
	p.Refresh(ctx)
	p.Refresh(ctx)
	if n := searches.Load(); n != 1 {
		t.Errorf("%d searches within the gap, want 1", n)
	}
	endGap(p)
	p.Refresh(ctx)
	if n := searches.Load(); n != 2 {
		t.Errorf("%d searches after the gap, want 2", n)
	}
	p.cycle(ctx, 0)
	if n := searches.Load(); n != 3 {
		t.Errorf("%d searches, want 3: the gap must not hold up a regular poll", n)
	}
}

func TestRefreshDuringPause(t *testing.T) {
	var requests atomic.Int32
	p := newPoller(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	p.Refresh(context.Background())
	endGap(p)
	p.Refresh(context.Background())
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests, want none during the pause", n-1)
	}
	if got := p.PanelData().Error; got != errTextRateLimit+"." {
		t.Errorf("error = %q", got)
	}
}

func TestRefreshOutlivesCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := newPoller(t, func(w http.ResponseWriter, _ *http.Request) {
		cancel() // the browser leaves during the poll
		io.WriteString(w, answer(0))
	})
	p.Refresh(ctx)
	if got := p.PanelData().Message; got != "No open pull requests." {
		t.Errorf("message = %q, want the result of the poll", got)
	}
}

// --- states without a result ------------------------------------------------------

func TestUnconfiguredSendsNothing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	for want, cfg := range map[string]config.GitHub{
		"GITHUB_TOKEN is not set": {Accounts: []string{"o"}},
		"set github.accounts":     {Token: testToken},
	} {
		cfg.APIURL, cfg.PollInterval = srv.URL, "1ms"
		ctx, cancel := context.WithCancel(context.Background())
		p := Start(ctx, cfg)
		time.Sleep(50 * time.Millisecond)
		cancel()
		p.Refresh(context.Background())
		if p.PanelData().Configured {
			t.Errorf("%q: the panel counts as configured", want)
		}
		if html := render(t, p.PanelData()); !strings.Contains(html, want) || strings.Contains(html, testToken) {
			t.Errorf("page = %q, want %q", html, want)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("%d requests without configuration", hits.Load())
	}
}

func TestWaitingAndShutdown(t *testing.T) {
	p := newPoller(t, github(answer(0)))
	if got := p.PanelData(); got.Message != "Waiting for the first answer from GitHub." || !got.Configured {
		t.Errorf("panel before the first poll = %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the poller did not stop")
	}
}

func TestDeletedAuthor(t *testing.T) {
	p := pullWith(t, map[string]any{"author": nil, "repository": map[string]any{"nameWithOwner": "o/r"}})
	r := p.row(time.Now())
	if r.Author != "ghost" {
		t.Errorf("author = %q, want ghost", r.Author)
	}
	if !r.Private {
		t.Error("a repository of unknown visibility must count as private")
	}
}
