package fixtures

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// The fake GitHub API of the pull request panel (openspec change
// github-prs-panel): the search query, the workflow runs and the commit
// status. All names are made up and all times relative to now.

// pullRequest is one made-up pull request. The empty value of a field means
// the usual case: mergeable, state CLEAN, no review, one successful run.
type pullRequest struct {
	number     int
	repo       string
	title      string
	author     string
	age        time.Duration
	private    bool
	draft      bool
	mergeable  string
	mergeState string
	review     string
	run        string // conclusion of the workflow run, "running" or "none"
	status     string // state of the commit status, "" = none
}

var pullRequests = []pullRequest{
	{number: 42, repo: "octo-home/home-dashboard", title: "Show open pull requests", author: "octo-agent", age: 3 * time.Hour},
	{number: 7, repo: "octo-home/family-budget", title: "Import the bank statements", author: "octo-agent", age: 26 * time.Hour, private: true, status: "success"},
	{number: 18, repo: "octo-home/linux-notes", title: "Bump actions/checkout from 6 to 7", author: "dependabot", age: 9 * 24 * time.Hour, run: "none"},
	{number: 5, repo: "octo-home/website", title: "<img src=x onerror=alert(1)> in a title", author: "octo-agent", age: 40 * time.Minute},
	{number: 101, repo: "octo-home/gitops", title: "Upgrade the ingress controller", author: "octo-agent", age: 2 * time.Hour, mergeState: "BLOCKED"},
	{number: 43, repo: "octo-home/home-dashboard", title: "Add a weather panel", author: "octo-agent", age: 5 * time.Hour, mergeState: "UNSTABLE", run: "failure"},
	{number: 12, repo: "octo-home/ansible", title: "Split the backup role into one role per host type and document every variable", author: "octo-home", age: 12 * 24 * time.Hour, mergeable: "CONFLICTING", mergeState: "DIRTY", run: "none"},
	{number: 44, repo: "octo-home/home-dashboard", title: "Rewrite the scheduler", author: "octo-agent", age: 30 * time.Hour, mergeState: "BLOCKED", review: "CHANGES_REQUESTED"},
	{number: 9, repo: "octo-home/website", title: "Compress the images", author: "octo-agent", age: 6 * time.Hour, mergeState: "UNSTABLE"},
	{number: 102, repo: "octo-home/gitops", title: "Move the database to the new node", author: "octo-agent", age: 4 * time.Minute, mergeState: "UNSTABLE", run: "running"},
	{number: 8, repo: "octo-home/family-budget", title: "Yearly report", author: "octo-agent", age: 8 * time.Hour, private: true, draft: true},
}

// elsewhere is opened by an account in the repository of someone else.
var elsewhere = pullRequest{number: 2718, repo: "octo-friend/weather-lib", title: "Fix the rounding of negative values",
	author: "octo-home", age: 4 * 24 * time.Hour, status: "pending", mergeState: "UNSTABLE", run: "none"}

func (p pullRequest) sha() string { return fmt.Sprintf("%040x", p.number) }

func (p pullRequest) node(now time.Time) map[string]any {
	or := func(s, fallback string) string {
		if s == "" {
			return fallback
		}
		return s
	}
	reviews := []map[string]string{}
	if p.review != "" {
		reviews = append(reviews, map[string]string{"state": p.review})
	}
	return map[string]any{
		"url":                      fmt.Sprintf("https://github.com/%s/pull/%d", p.repo, p.number),
		"number":                   p.number,
		"title":                    p.title,
		"isDraft":                  p.draft,
		"createdAt":                now.Add(-p.age).UTC().Format(time.RFC3339),
		"updatedAt":                now.Add(-p.age / 2).UTC().Format(time.RFC3339),
		"mergeable":                or(p.mergeable, "MERGEABLE"),
		"mergeStateStatus":         or(p.mergeState, "CLEAN"),
		"headRefOid":               p.sha(),
		"author":                   map[string]string{"login": p.author},
		"repository":               map[string]any{"nameWithOwner": p.repo, "isPrivate": p.private},
		"latestOpinionatedReviews": map[string]any{"nodes": reviews},
	}
}

func serveGitHub(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("X-RateLimit-Remaining", "4999")

	if r.URL.Path == "/graphql" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		serveSearches(w, r)
		return
	}

	// /repos/{owner}/{repo}/actions/runs and /repos/{owner}/{repo}/commits/{sha}/status
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/"), "/")
	for _, p := range append([]pullRequest{elsewhere}, pullRequests...) {
		if len(parts) < 4 || r.Method != http.MethodGet || parts[0]+"/"+parts[1] != p.repo {
			continue
		}
		rest := strings.Join(parts[2:], "/")
		if rest == "actions/runs" && r.URL.Query().Get("head_sha") == p.sha() {
			writeJSON(w, p.runs())
			return
		}
		if rest == "commits/"+p.sha()+"/status" {
			writeJSON(w, p.commitStatus())
			return
		}
	}
	http.NotFound(w, r)
}

// serveSearches answers the dashboard's query: variable q0 is the search
// text of the result s0, and so on. A "user:" search finds the pull requests
// of the made-up repositories, an "author:" search one of them again and one
// elsewhere, so that duplicates occur.
func serveSearches(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Variables map[string]string `json:"variables"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	now := time.Now()
	data := map[string]any{}
	for name, text := range body.Variables {
		found := pullRequests
		if strings.Contains(text, " author:") {
			found = []pullRequest{pullRequests[0], elsewhere}
		}
		nodes := make([]map[string]any, 0, len(found))
		for _, p := range found {
			nodes = append(nodes, p.node(now))
		}
		data["s"+strings.TrimPrefix(name, "q")] = map[string]any{"issueCount": len(nodes), "nodes": nodes}
	}
	writeJSON(w, map[string]any{"data": data})
}

func (p pullRequest) runs() map[string]any {
	runs := []map[string]any{}
	switch p.run {
	case "none":
	case "running":
		runs = append(runs, map[string]any{"id": 1, "workflow_id": 1, "event": "pull_request", "status": "in_progress", "conclusion": nil})
	case "":
		runs = append(runs, map[string]any{"id": 1, "workflow_id": 1, "event": "pull_request", "status": "completed", "conclusion": "success"})
	default:
		runs = append(runs, map[string]any{"id": 1, "workflow_id": 1, "event": "pull_request", "status": "completed", "conclusion": p.run})
	}
	return map[string]any{"total_count": len(runs), "workflow_runs": runs}
}

// commitStatus answers "pending" for a commit without any status, like GitHub.
func (p pullRequest) commitStatus() map[string]any {
	if p.status == "" {
		return map[string]any{"state": "pending", "total_count": 0}
	}
	return map[string]any{"state": p.status, "total_count": 1}
}
