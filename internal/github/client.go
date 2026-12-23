// Package github reads the open pull requests of the configured accounts for
// the pull request panel (openspec change github-prs-panel). It only reads:
// the client can send one fixed search query and two GET requests about the
// checks of a commit, and nothing that changes anything on GitHub.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
)

const (
	requestTimeout = 10 * time.Second
	// maxResponseBytes caps an answer; a larger one is an error.
	maxResponseBytes = 4 << 20
	// searchSize is the number of results per search, without paging.
	searchSize = 50
	// maxPulls limits the rows and, with two requests per row, the load:
	// 50 × 2 × 30 polls = 3,000 of GitHub's 5,000 requests per hour.
	maxPulls = 50
	// defaultPause applies when GitHub reports a rate limit without a time.
	defaultPause = time.Minute
)

// pollError is a failed request. Its text is one of the fixed sentences
// below, so neither the page nor the log can repeat text from GitHub, a
// repository name or the token.
type pollError struct {
	text   string
	detail string        // for the log only: a status code or a network error
	pause  time.Duration // > 0: a rate limit, ask again only after this time
}

func (e *pollError) Error() string { return e.text }

const (
	errTextToken       = "GitHub rejected the token"
	errTextRefused     = "GitHub refused access"
	errTextRateLimit   = "GitHub's rate limit is reached"
	errTextUnreachable = "GitHub could not be reached"
	errTextAnswer      = "GitHub sent an unexpected answer"
)

// pull is one pull request of the search result. Pointers tell a missing
// value from false or an empty list: missing must never look like good.
type pull struct {
	URL              string    `json:"url"`
	Number           int       `json:"number"`
	Title            string    `json:"title"`
	IsDraft          *bool     `json:"isDraft"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	Mergeable        string    `json:"mergeable"`
	MergeStateStatus string    `json:"mergeStateStatus"`
	HeadRefOid       string    `json:"headRefOid"`
	Author           *struct {
		Login string `json:"login"`
	} `json:"author"`
	Repository *struct {
		NameWithOwner string `json:"nameWithOwner"`
		IsPrivate     *bool  `json:"isPrivate"`
	} `json:"repository"`
	Reviews *struct {
		Nodes []struct {
			State string `json:"state"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`

	checks checkState // filled in by Client.checks
}

// searchResult is what one poll found.
type searchResult struct {
	pulls         []pull
	unreadable    int      // entries without data or with an unsafe link
	incomplete    bool     // more exist than were returned or are kept
	errorTypes    []string // types of the GraphQL errors, for the log
	rateRemaining string   // for the log
}

// Client talks to the GitHub API with one token.
type Client struct {
	baseURL  string
	token    string
	accounts []string
	http     *http.Client
}

// NewClient builds the client from the github config.
func NewClient(cfg config.GitHub) *Client {
	return &Client{
		baseURL:  strings.TrimSuffix(cfg.APIURL, "/"),
		token:    cfg.Token,
		accounts: cfg.Accounts,
		http: &http.Client{
			Timeout: requestTimeout,
			// Never follow redirects: the token goes to the configured
			// address only.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// do sends one request and decodes the JSON answer into out.
func (c *Client) do(req *http.Request, out any) (http.Header, *pollError) {
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "home-dashboard")

	resp, err := c.http.Do(req)
	if err != nil {
		// http.Client wraps the error with the address, which can hold a
		// repository name: keep only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, &pollError{text: errTextUnreachable, detail: err.Error()}
	}
	defer resp.Body.Close()

	status := &pollError{text: errTextAnswer, detail: fmt.Sprintf("status %d", resp.StatusCode)}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		status.text = errTextToken
		return nil, status
	case http.StatusForbidden, http.StatusTooManyRequests:
		status.text = errTextRefused
		pause, limited := rateLimitPause(resp.Header, time.Now())
		if limited || resp.StatusCode == http.StatusTooManyRequests {
			status.text, status.pause = errTextRateLimit, pause
		}
		return nil, status
	default:
		return nil, status
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &pollError{text: errTextUnreachable, detail: "reading the answer failed"}
	}
	if len(body) > maxResponseBytes {
		return nil, &pollError{text: errTextAnswer, detail: "answer too large"}
	}
	if err := json.Unmarshal(body, out); err != nil {
		// The JSON error can quote a value from the answer, so it is left out.
		return nil, &pollError{text: errTextAnswer, detail: "invalid JSON"}
	}
	return resp.Header, nil
}

// rateLimitPause reads how long GitHub wants us to wait. limited is false
// when the headers do not speak of a limit; the pause is then the default.
func rateLimitPause(h http.Header, now time.Time) (pause time.Duration, limited bool) {
	secs, err := strconv.ParseInt(h.Get("Retry-After"), 10, 64)
	if err != nil {
		if h.Get("X-RateLimit-Remaining") != "0" {
			return defaultPause, false
		}
		reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
		if err != nil {
			return defaultPause, true
		}
		secs = reset - now.Unix() + 1
	}
	// GitHub's windows are an hour long; the upper bound only keeps a broken
	// header from overflowing the duration.
	secs = min(max(secs, 1), 24*60*60)
	return time.Duration(secs) * time.Second, true
}

const pullFields = `
fragment result on SearchResultItemConnection {
  issueCount
  nodes { ... on PullRequest {
    url number title isDraft createdAt updatedAt mergeable mergeStateStatus headRefOid
    author { login }
    repository { nameWithOwner isPrivate }
    latestOpinionatedReviews(first: 20, writersOnly: true) { nodes { state } }
  } }
}`

// search finds the open pull requests in the accounts' repositories and
// those the accounts opened elsewhere, with one request: every search is a
// field s0, s1, … of the query and gets its text from the variable q0, q1, …
func (c *Client) search(ctx context.Context) (searchResult, *pollError) {
	var params, fields strings.Builder
	vars := map[string]string{}
	for _, account := range c.accounts {
		for _, qualifier := range []string{"user", "author"} {
			i := len(vars)
			fmt.Fprintf(&params, "$q%d: String! ", i)
			fmt.Fprintf(&fields, "s%d: search(type: ISSUE, first: %d, query: $q%d) { ...result }\n", i, searchSize, i)
			vars[fmt.Sprintf("q%d", i)] = "is:pr is:open archived:false sort:updated-desc " + qualifier + ":" + account
		}
	}
	body, err := json.Marshal(map[string]any{
		"query":     fmt.Sprintf("query(%s) {\n%s}%s", params.String(), fields.String(), pullFields),
		"variables": vars,
	})
	if err != nil {
		return searchResult{}, &pollError{text: errTextAnswer, detail: "building the query failed"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/graphql", bytes.NewReader(body))
	if err != nil {
		return searchResult{}, &pollError{text: errTextUnreachable, detail: "building the request failed"}
	}
	req.Header.Set("Content-Type", "application/json")

	var answer struct {
		Data map[string]*struct {
			IssueCount int     `json:"issueCount"`
			Nodes      []*pull `json:"nodes"`
		} `json:"data"`
		Errors []struct {
			Type string `json:"type"`
		} `json:"errors"`
	}
	header, perr := c.do(req, &answer)
	if perr != nil {
		return searchResult{}, perr
	}

	res := searchResult{rateRemaining: header.Get("X-RateLimit-Remaining")}
	for _, e := range answer.Errors {
		if !slices.Contains(res.errorTypes, e.Type) {
			res.errorTypes = append(res.errorTypes, e.Type)
		}
	}
	if slices.Contains(res.errorTypes, "RATE_LIMITED") {
		pause, _ := rateLimitPause(header, time.Now())
		return res, &pollError{text: errTextRateLimit, detail: "RATE_LIMITED", pause: pause}
	}

	seen := map[string]bool{}
	for i := range vars {
		s := answer.Data["s"+strings.TrimPrefix(i, "q")]
		if s == nil || s.Nodes == nil {
			// A partial list would look as if pull requests were merged.
			res.pulls = nil
			return res, &pollError{text: errTextAnswer, detail: "a search is missing"}
		}
		if s.IssueCount > len(s.Nodes) {
			res.incomplete = true
		}
		for _, p := range s.Nodes {
			switch {
			case p == nil || p.Number == 0 || p.Repository == nil || !safeLink(p.URL):
				res.unreadable++
			case !seen[p.URL]:
				seen[p.URL] = true
				res.pulls = append(res.pulls, *p)
			}
		}
	}
	slices.SortFunc(res.pulls, func(a, b pull) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.URL, b.URL)
	})
	if len(res.pulls) > maxPulls {
		res.pulls, res.incomplete = res.pulls[:maxPulls], true
	}
	return res, nil
}

// safeLink accepts only pages of github.com itself: the address becomes a
// link on the page.
func safeLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil
}

// The two values that go into the path of a request.
var (
	repoRE = regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9._-]+$`)
	shaRE  = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

// checks reads the check state of a pull request's last commit from the
// workflow runs and the commit statuses. The state is unknown when either
// cannot be read, unless the other one already shows a failure.
func (c *Client) checks(ctx context.Context, p *pull) (checkState, *pollError) {
	repo := p.Repository.NameWithOwner
	if !repoRE.MatchString(repo) || strings.HasSuffix(repo, "/..") || strings.HasSuffix(repo, "/.") ||
		!shaRE.MatchString(p.HeadRefOid) {
		return checksUnknown, &pollError{text: errTextAnswer, detail: "unexpected repository name or commit"}
	}
	base := c.baseURL + "/repos/" + repo

	var runs workflowRuns
	runState, err := checksUnknown, c.get(ctx, base+"/actions/runs?per_page=30&head_sha="+p.HeadRefOid, &runs)
	if err == nil {
		runState = runs.checkState()
	} else if err.pause > 0 {
		return checksUnknown, err
	}
	var commit commitStatus
	commitState, err2 := checksUnknown, c.get(ctx, base+"/commits/"+p.HeadRefOid+"/status", &commit)
	if err2 == nil {
		commitState = commit.checkState()
	} else {
		err = err2
	}
	return combine(runState, commitState), err
}

func (c *Client) get(ctx context.Context, address string, out any) *pollError {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return &pollError{text: errTextUnreachable, detail: "building the request failed"}
	}
	_, perr := c.do(req, out)
	return perr
}
