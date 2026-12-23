package config

import (
	"strings"
	"testing"
)

const dummyGitHubToken = "dummy-github-token"

func TestLoadGitHubDefaults(t *testing.T) {
	// No section at all: valid, and not configured.
	cfg, err := Load(writeConfig(t, `database_url: "postgres://x"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GitHub.Configured() {
		t.Error("configured without a github section")
	}

	// Token and accounts only: the other two keys get their defaults.
	t.Setenv("GITHUB_TOKEN", dummyGitHubToken)
	section := `database_url: "postgres://x"
github:
  token: "${GITHUB_TOKEN}"
  accounts: ["Sigurs", "SigursAgent"]`
	cfg, err = Load(writeConfig(t, section))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	g := cfg.GitHub
	if !g.Configured() || g.Token != dummyGitHubToken || len(g.Accounts) != 2 {
		t.Errorf("section not loaded: %d accounts, configured %v", len(g.Accounts), g.Configured())
	}
	if g.APIURL != "https://api.github.com" || g.PollInterval != "2m" {
		t.Errorf("defaults = %q, %q", g.APIURL, g.PollInterval)
	}

	// An unset token is valid and means "not configured".
	t.Setenv("GITHUB_TOKEN", "")
	cfg, err = Load(writeConfig(t, section))
	if err != nil {
		t.Fatalf("Load without a token: %v", err)
	}
	if cfg.GitHub.Configured() {
		t.Error("configured without a token")
	}
}

func TestLoadGitHubValidation(t *testing.T) {
	tests := []struct {
		name, yaml, wantErr string
	}{
		{"search syntax", `accounts: ["Sigurs is:closed"]`, `github.accounts: "Sigurs is:closed"`},
		{"empty account", `accounts: [""]`, `github.accounts: ""`},
		{"too many accounts", `accounts: [a, b, c, d, e, f, g, h, i, j, k]`, "github.accounts: at most 10"},
		{"script URL", `api_url: "javascript:alert(1)"`, "github.api_url: must be an http or https URL"},
		{"relative URL", `api_url: "api.github.com"`, "github.api_url: must be an http or https URL"},
		{"bad interval", `poll_interval: "soon"`, `github.poll_interval: bad duration "soon"`},
		{"zero interval", `poll_interval: "0s"`, `github.poll_interval: "0s" must be greater than 0`},
		{"negative interval", `poll_interval: "-1m"`, `github.poll_interval: "-1m" must be greater than 0`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, `database_url: "postgres://x"
github:
  token: "`+dummyGitHubToken+`"
  `+tt.yaml))
			if err == nil {
				t.Fatalf("Load succeeded, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			if strings.Contains(err.Error(), dummyGitHubToken) {
				t.Error("the error contains the token")
			}
		})
	}
}
