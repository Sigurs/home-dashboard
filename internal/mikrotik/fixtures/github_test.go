package fixtures

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func githubRequest(t *testing.T, method, path, auth, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)
	return rec
}

func TestGitHubRequiresBearer(t *testing.T) {
	for _, auth := range []string{"", "Basic abc"} {
		for _, path := range []string{"/graphql", "/repos/octo-home/website/actions/runs"} {
			if rec := githubRequest(t, http.MethodPost, path, auth, "{}"); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s with %q = %d, want 401", path, auth, rec.Code)
			}
		}
	}
}

func TestGitHubSearchAndChecks(t *testing.T) {
	rec := githubRequest(t, http.MethodPost, "/graphql", "Bearer dummy",
		`{"variables":{"q0":"is:pr user:octo-home","q1":"is:pr author:octo-home"}}`)
	var out struct {
		Data map[string]struct {
			IssueCount int
			Nodes      []struct {
				URL        string
				HeadRefOid string
				Title      string
				Repository struct {
					NameWithOwner string
					IsPrivate     bool
				}
			}
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	user, author := out.Data["s0"], out.Data["s1"]
	if user.IssueCount != len(pullRequests) || len(author.Nodes) != 2 {
		t.Fatalf("got %d and %d results", user.IssueCount, len(author.Nodes))
	}
	if user.Nodes[0].URL != author.Nodes[0].URL {
		t.Error("the searches share no pull request")
	}
	private, html := false, false
	for _, n := range append(user.Nodes, author.Nodes...) {
		private = private || n.Repository.IsPrivate
		html = html || strings.Contains(n.Title, "<img")
		// Both check endpoints know every listed commit.
		for _, path := range []string{"/actions/runs?head_sha=" + n.HeadRefOid, "/commits/" + n.HeadRefOid + "/status"} {
			rec := githubRequest(t, http.MethodGet, "/repos/"+n.Repository.NameWithOwner+path, "Bearer dummy", "")
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "total_count") {
				t.Errorf("%s = %d", path, rec.Code)
			}
		}
	}
	if !private || !html {
		t.Errorf("private %v, HTML title %v; want both", private, html)
	}
}
