package github

import (
	"fmt"
	"slices"
	"time"
)

// Row is one pull request on the page.
type Row struct {
	URL     string
	Number  int
	Repo    string
	Title   string
	Author  string
	Age     string
	Status  string
	Mark    string // the theme's icon, a different one for every status
	Reason  string
	Private bool // blur the repository and title until clicked
}

// Panel is the input of the "prs" template.
type Panel struct {
	Configured bool     // false: there is nothing to refresh
	Message    string   // shown instead of rows: not configured, no result yet, none open
	Error      string   // the last update failed
	Notes      []string // what is missing from the list
	Rows       []Row
}

// PanelData builds the panel from the poller's last result; it never talks to
// GitHub.
func (p *Poller) PanelData() Panel {
	if len(p.cfg.Accounts) == 0 {
		return Panel{Message: "Not configured: set github.accounts in the config file."}
	}
	if p.cfg.Token == "" {
		return Panel{Message: "Not configured: GITHUB_TOKEN is not set."}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.lastOK.IsZero() {
		if p.errText != "" {
			return Panel{Configured: true, Error: p.errText + "."}
		}
		return Panel{Configured: true, Message: "Waiting for the first answer from GitHub."}
	}

	panel := Panel{Configured: true}
	if p.errText != "" {
		panel.Error = fmt.Sprintf("Update failed: %s. Last updated %s ago.", p.errText, age(now.Sub(p.lastOK)))
	}
	if p.last.incomplete {
		panel.Notes = append(panel.Notes, "Not all open pull requests are shown.")
	}
	if n := p.last.unreadable; n == 1 {
		panel.Notes = append(panel.Notes, "1 pull request could not be read.")
	} else if n > 1 {
		panel.Notes = append(panel.Notes, fmt.Sprintf("%d pull requests could not be read.", n))
	}

	// p.last.pulls is sorted by the last update, and a stable sort keeps
	// that order within a status.
	for i := range p.last.pulls {
		panel.Rows = append(panel.Rows, p.last.pulls[i].row(now))
	}
	slices.SortStableFunc(panel.Rows, func(a, b Row) int {
		return statusOrder[status(a.Status)] - statusOrder[status(b.Status)]
	})
	if len(panel.Rows) == 0 && p.last.unreadable == 0 {
		panel.Message = "No open pull requests."
	}
	return panel
}

func (p *pull) row(now time.Time) Row {
	s, reason := p.status()
	r := Row{
		URL: p.URL, Number: p.Number, Repo: p.Repository.NameWithOwner, Title: p.Title,
		Author: "ghost", // GitHub's own name for a deleted account
		Age:    age(now.Sub(p.CreatedAt)),
		Status: string(s), Mark: statusMarks[s], Reason: reason,
		// Not known counts as private.
		Private: p.Repository.IsPrivate == nil || *p.Repository.IsPrivate,
	}
	if p.Author != nil && p.Author.Login != "" {
		r.Author = p.Author.Login
	}
	return r
}

// age renders a duration as short as possible: 34m, 3h, 9d.
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	default:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	}
}
