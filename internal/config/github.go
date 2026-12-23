package config

import (
	"fmt"
	"net/url"
	"regexp"
	"time"
)

// maxGitHubAccounts keeps the search query small: every account adds two
// searches to it.
const maxGitHubAccounts = 10

// GitHub holds the settings of the pull request panel (openspec change
// github-prs-panel). Without a token or accounts nothing is sent to GitHub.
type GitHub struct {
	Token        string   `yaml:"token"`
	Accounts     []string `yaml:"accounts"`
	APIURL       string   `yaml:"api_url"`
	PollInterval string   `yaml:"poll_interval"`
}

// Configured reports whether there is something to ask GitHub and a token to
// ask it with.
func (g GitHub) Configured() bool {
	return g.Token != "" && len(g.Accounts) > 0
}

// The account names go into a search text, so nothing but a plain name may
// pass: a space would start another search term.
var githubNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)

// validate never puts the token in an error: the error is logged.
func (g GitHub) validate() error {
	if len(g.Accounts) > maxGitHubAccounts {
		return fmt.Errorf("github.accounts: at most %d accounts, got %d", maxGitHubAccounts, len(g.Accounts))
	}
	for _, a := range g.Accounts {
		if !githubNameRE.MatchString(a) {
			return fmt.Errorf("github.accounts: %q is not a GitHub user or organization name", a)
		}
	}
	u, err := url.Parse(g.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("github.api_url: must be an http or https URL, got %q", g.APIURL)
	}
	poll, err := time.ParseDuration(g.PollInterval)
	if err != nil {
		return fmt.Errorf("github.poll_interval: bad duration %q", g.PollInterval)
	}
	if poll <= 0 {
		return fmt.Errorf("github.poll_interval: %q must be greater than 0", g.PollInterval)
	}
	return nil
}
