package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig puts content in a temp file and returns its path.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, `database_url: "postgres://localhost/db"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Listen != ":8080" {
		t.Errorf("listen = %q, want :8080", cfg.Listen)
	}
	if cfg.Timezone != "Europe/Helsinki" {
		t.Errorf("timezone = %q, want Europe/Helsinki", cfg.Timezone)
	}
	if cfg.DatabaseURL != "postgres://localhost/db" {
		t.Errorf("database_url = %q", cfg.DatabaseURL)
	}
	if cfg.Mikrotik.BaseURL != "https://192.168.88.1" || cfg.Mikrotik.User != "dashboard" ||
		cfg.Mikrotik.WANInterface != "ether1" || cfg.Mikrotik.WiFiSource != "wifi" ||
		cfg.Mikrotik.PollInterval != "10s" {
		t.Errorf("mikrotik defaults not applied: %+v", cfg.Mikrotik)
	}
	if cfg.Electricity.URL != "https://api.spot-hinta.fi/TodayAndDayForward" ||
		cfg.Electricity.VATPercent != 25.5 || cfg.Electricity.CheapBelow != 5.0 ||
		cfg.Electricity.ExpensiveAbove != 15.0 {
		t.Errorf("electricity defaults not applied: %+v", cfg.Electricity)
	}
	if len(cfg.Electricity.Windows) != 2 || cfg.Electricity.Windows[0] != "1h" ||
		cfg.Electricity.Windows[1] != "3h" {
		t.Errorf("windows default = %v, want [1h 3h]", cfg.Electricity.Windows)
	}
	if len(cfg.Checks) != 0 {
		t.Errorf("checks = %v, want empty", cfg.Checks)
	}
}

func TestLoadEnvExpansion(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://env-set/db")
	cfg, err := Load(writeConfig(t, `database_url: "${DATABASE_URL}"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://env-set/db" {
		t.Errorf("database_url = %q, want the environment value", cfg.DatabaseURL)
	}

	// An unset variable expands to the empty string, so a required value
	// built from it fails validation with a clear message.
	t.Setenv("DATABASE_URL", "")
	_, err = Load(writeConfig(t, `database_url: "${HOME_DASHBOARD_UNSET_VAR}"`))
	if err == nil || !strings.Contains(err.Error(), "database_url is required") {
		t.Errorf("unset var: err = %v, want database_url required", err)
	}
}

// TestLoadCheckPrivate covers the per-check privacy flag: private blurs
// the check's name on the panel until clicked (owner request).
func TestLoadCheckPrivate(t *testing.T) {
	cfg, err := Load(writeConfig(t, `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: http, target: "https://nas.lan", private: true}
  - {name: "Router", type: tcp, target: "192.168.88.1:443"}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Checks[0].Private {
		t.Error(`checks[0].Private = false, want true for private: true`)
	}
	if cfg.Checks[1].Private {
		t.Error("checks[1].Private = true, want false when the key is absent")
	}
}

// TestLoadWebSearchURL covers the optional web-search key (phase-05b):
// parsing, the empty default, and the ${SEARXNG_URL} expansion end to end.
func TestLoadWebSearchURL(t *testing.T) {
	cfg, err := Load(writeConfig(t, `database_url: "postgres://x"
websearch_url: "https://searx.example.com"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WebSearchURL != "https://searx.example.com" {
		t.Errorf("websearch_url = %q", cfg.WebSearchURL)
	}

	// Omitted key: empty means "no web search" (validated as such).
	cfg, err = Load(writeConfig(t, `database_url: "postgres://x"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WebSearchURL != "" {
		t.Errorf("websearch_url = %q, want empty", cfg.WebSearchURL)
	}

	// ${SEARXNG_URL} expansion: set → the environment value …
	t.Setenv("SEARXNG_URL", "http://127.0.0.1:9")
	cfg, err = Load(writeConfig(t, `database_url: "postgres://x"
websearch_url: "${SEARXNG_URL}"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WebSearchURL != "http://127.0.0.1:9" {
		t.Errorf("websearch_url = %q, want the environment value", cfg.WebSearchURL)
	}

	// … unset → the empty string, which is valid (no web search).
	cfg, err = Load(writeConfig(t, `database_url: "postgres://x"
websearch_url: "${SEARXNG_URL_UNSET_VAR}"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WebSearchURL != "" {
		t.Errorf("websearch_url = %q, want empty for an unset variable", cfg.WebSearchURL)
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "unknown check type",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "ping", type: icmp, target: "nas.lan"}`,
			wantErr: `check "ping": unknown type "icmp"`,
		},
		{
			name: "duplicate check name",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: http, target: "https://nas.lan"}
  - {name: "NAS web", type: tcp, target: "nas.lan:80"}`,
			wantErr: `check "NAS web": duplicate name`,
		},
		{
			name: "bad mikrotik poll interval",
			yaml: `database_url: "postgres://x"
mikrotik:
  poll_interval: "abc"`,
			wantErr: `mikrotik.poll_interval: bad duration "abc"`,
		},
		{
			name: "bad check interval",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: http, target: "https://nas.lan", interval: "30"}`,
			wantErr: `check "NAS web": bad interval "30"`,
		},
		{
			name: "zero mikrotik poll interval",
			yaml: `database_url: "postgres://x"
mikrotik:
  poll_interval: "0s"`,
			wantErr: `mikrotik.poll_interval: "0s" must be greater than 0`,
		},
		{
			name: "zero check interval",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: tcp, target: "nas.lan:80", interval: "0s"}`,
			wantErr: `check "NAS web": interval "0s" must be greater than 0`,
		},
		{
			name: "zero check timeout",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: tcp, target: "nas.lan:80", timeout: "0s"}`,
			wantErr: `check "NAS web": timeout "0s" must be greater than 0`,
		},
		{
			name: "negative mikrotik poll interval",
			yaml: `database_url: "postgres://x"
mikrotik:
  poll_interval: "-1s"`,
			wantErr: `mikrotik.poll_interval: "-1s" must be greater than 0`,
		},
		{
			name: "negative check interval",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: tcp, target: "nas.lan:80", interval: "-1s"}`,
			wantErr: `check "NAS web": interval "-1s" must be greater than 0`,
		},
		{
			name: "negative check timeout",
			yaml: `database_url: "postgres://x"
checks:
  - {name: "NAS web", type: tcp, target: "nas.lan:80", timeout: "-1s"}`,
			wantErr: `check "NAS web": timeout "-1s" must be greater than 0`,
		},
		{
			name: "bad window duration",
			yaml: `database_url: "postgres://x"
electricity:
  windows: ["1h", "soon"]`,
			wantErr: `electricity.windows[1]: bad duration "soon"`,
		},
		{
			name: "cheap_below equals expensive_above",
			yaml: `database_url: "postgres://x"
electricity:
  cheap_below: 15.0
  expensive_above: 15.0`,
			wantErr: "cheap_below (15) must be below expensive_above (15)",
		},
		{
			name: "cheap_below above expensive_above",
			yaml: `database_url: "postgres://x"
electricity:
  cheap_below: 20.0
  expensive_above: 15.0`,
			wantErr: "cheap_below (20) must be below expensive_above (15)",
		},
		{
			name:    "empty database_url",
			yaml:    `database_url: ""`,
			wantErr: "database_url is required",
		},
		{
			name: "websearch_url with javascript scheme",
			yaml: `database_url: "postgres://x"
websearch_url: "javascript:alert(1)"`,
			wantErr: `websearch_url: must be an http or https URL, got "javascript:alert(1)"`,
		},
		{
			name: "websearch_url without scheme",
			yaml: `database_url: "postgres://x"
websearch_url: "searx.lan"`,
			wantErr: `websearch_url: must be an http or https URL`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tt.yaml))
			if err == nil {
				t.Fatalf("Load succeeded, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("/nonexistent/config.yaml")
	if err == nil || !strings.Contains(err.Error(), "/nonexistent/config.yaml") {
		t.Errorf("err = %v, want it to name the path", err)
	}
}

// TestExampleConfig checks that the shipped config.example.yaml parses once
// both environment variables are set.
func TestExampleConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/db")
	t.Setenv("MIKROTIK_PASSWORD", "dummy")
	t.Setenv("GITHUB_TOKEN", "")

	cfg, err := Load("../../config.example.yaml")
	if err != nil {
		t.Fatalf("Load(config.example.yaml): %v", err)
	}
	if cfg.DatabaseURL != "postgres://example/db" {
		t.Errorf("database_url = %q", cfg.DatabaseURL)
	}
	if len(cfg.Checks) != 3 {
		t.Errorf("len(checks) = %d, want 3", len(cfg.Checks))
	}
	// The example sets interval: "60s" on one check; the others get the
	// §6 default of 30s.
	if cfg.Checks[2].Interval != "60s" || cfg.Checks[0].Interval != "30s" {
		t.Errorf("check intervals = %q, %q", cfg.Checks[0].Interval, cfg.Checks[2].Interval)
	}
	if len(cfg.GitHub.Accounts) == 0 || cfg.GitHub.Configured() {
		t.Errorf("github: %d accounts, configured %v; want accounts and no token",
			len(cfg.GitHub.Accounts), cfg.GitHub.Configured())
	}
}
