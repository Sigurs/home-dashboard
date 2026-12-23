// Package config loads, expands, defaults and validates the dashboard
// configuration (PLAN.md §6, §9).
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	// go.yaml.in/yaml/v4 is the approved YAML library (PLAN.md §3); it keeps
	// the yaml.v3 struct-tag API.
	yaml "go.yaml.in/yaml/v4"
)

// Config mirrors config.example.yaml (PLAN.md §9).
type Config struct {
	Listen      string `yaml:"listen"`
	DatabaseURL string `yaml:"database_url"`
	Timezone    string `yaml:"timezone"`
	// WebSearchURL is the base URL of the owner's SearXNG instance, used by
	// the search box's web-search fallback. Optional: empty means "no web
	// search" (no third-party requests). Set via websearch_url:
	// "${SEARXNG_URL}" — os.ExpandEnv turns an unset variable into "".
	WebSearchURL string      `yaml:"websearch_url"`
	Mikrotik     Mikrotik    `yaml:"mikrotik"`
	Electricity  Electricity `yaml:"electricity"`
	SNMP         SNMP        `yaml:"snmp"`
	GitHub       GitHub      `yaml:"github"`
	Checks       []Check     `yaml:"checks"`
}

// Mikrotik holds the router connection settings.
type Mikrotik struct {
	BaseURL            string `yaml:"base_url"`
	User               string `yaml:"user"`
	Password           string `yaml:"password"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
	CAFile             string `yaml:"ca_file"`
	WANInterface       string `yaml:"wan_interface"`
	WiFiSource         string `yaml:"wifi_source"`
	// PollInterval is a string, not a time.Duration: yaml cannot unmarshal
	// "10s" into time.Duration, and keeping it a string lets validate()
	// report bad durations with the field name.
	PollInterval string `yaml:"poll_interval"`
}

// Electricity holds the spot-price settings.
type Electricity struct {
	URL            string   `yaml:"url"`
	VATPercent     float64  `yaml:"vat_percent"`
	MarginCPerKWh  float64  `yaml:"margin_c_per_kwh"`
	CheapBelow     float64  `yaml:"cheap_below"`
	ExpensiveAbove float64  `yaml:"expensive_above"`
	Windows        []string `yaml:"windows"`
}

// Check is one status-check target. The checkers themselves arrive in phase 4;
// this phase only loads and validates them.
type Check struct {
	Name          string `yaml:"name"`
	Type          string `yaml:"type"`
	Target        string `yaml:"target"`
	Group         string `yaml:"group"`
	Interval      string `yaml:"interval"`
	Timeout       string `yaml:"timeout"`
	ExpectStatus  int    `yaml:"expect_status"`
	TLSSkipVerify bool   `yaml:"tls_skip_verify"`
	// Private blurs the check's name on the panel until clicked (the
	// same reveal mechanism as the public IP and MACs) — for services
	// whose name alone is sensitive on a shared screen.
	Private bool `yaml:"private"`
	// SNMPEnabled switches CPU/memory/disk metrics on for this check;
	// SNMPHost is the host (or host:port) they are read from.
	SNMPEnabled bool   `yaml:"snmp_enabled"`
	SNMPHost    string `yaml:"snmp_host"`
}

// defaults returns the values for every key that may be absent, except
// database_url — the one key with no default (PLAN.md §9).
func defaults() Config {
	return Config{
		Listen:   ":8080",
		Timezone: "Europe/Helsinki",
		Mikrotik: Mikrotik{
			BaseURL:      "https://192.168.88.1",
			User:         "dashboard",
			WANInterface: "ether1",
			WiFiSource:   "wifi",
			PollInterval: "10s",
		},
		Electricity: Electricity{
			URL:            "https://api.spot-hinta.fi/TodayAndDayForward",
			VATPercent:     25.5,
			CheapBelow:     5.0,
			ExpensiveAbove: 15.0,
			Windows:        []string{"1h", "3h"},
		},
		SNMP:   SNMP{AuthProtocol: "sha256"},
		GitHub: GitHub{APIURL: "https://api.github.com", PollInterval: "2m"},
	}
}

// Load reads the config file at path, expands ${VAR} references from the
// environment, applies defaults and validates. Secrets (DATABASE_URL,
// MIKROTIK_PASSWORD, SNMP_AUTH_PASSPHRASE, SNMP_PRIV_PASSPHRASE,
// GITHUB_TOKEN) come only from the environment, never from committed files.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	// os.ExpandEnv replaces every ${VAR} (and $VAR) with the environment
	// value, or with the empty string when the variable is unset. Config
	// files are trusted input, so expanding the whole file is fine.
	expanded := os.ExpandEnv(string(raw))

	cfg := defaults()
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}

	// Per-check scheduling defaults (PLAN.md §6); applied before validate so
	// an absent interval/timeout never fails duration parsing.
	for i := range cfg.Checks {
		if cfg.Checks[i].Interval == "" {
			cfg.Checks[i].Interval = "30s"
		}
		if cfg.Checks[i].Timeout == "" {
			cfg.Checks[i].Timeout = "5s"
		}
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// validate rejects the four failure modes of PLAN.md §9 with messages that
// name the offending key, check or value.
func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return errors.New("database_url is required (set the DATABASE_URL environment variable)")
	}
	// The optional web-search URL goes into the page and the browser opens
	// it, so a typo must never become a script URL: http/https only (the
	// same rule links use for entries, §6).
	if c.WebSearchURL != "" {
		u, err := url.Parse(c.WebSearchURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("websearch_url: must be an http or https URL, got %q", c.WebSearchURL)
		}
	}
	if c.Electricity.CheapBelow >= c.Electricity.ExpensiveAbove {
		return fmt.Errorf("electricity: cheap_below (%g) must be below expensive_above (%g)",
			c.Electricity.CheapBelow, c.Electricity.ExpensiveAbove)
	}
	poll, err := time.ParseDuration(c.Mikrotik.PollInterval)
	if err != nil {
		return fmt.Errorf("mikrotik.poll_interval: bad duration %q", c.Mikrotik.PollInterval)
	}
	if poll <= 0 {
		return fmt.Errorf("mikrotik.poll_interval: %q must be greater than 0", c.Mikrotik.PollInterval)
	}
	for i, w := range c.Electricity.Windows {
		if _, err := time.ParseDuration(w); err != nil {
			return fmt.Errorf("electricity.windows[%d]: bad duration %q", i, w)
		}
	}
	if err := c.SNMP.validate(); err != nil {
		return err
	}
	if err := c.GitHub.validate(); err != nil {
		return err
	}

	seen := make(map[string]bool, len(c.Checks))
	for _, ch := range c.Checks {
		switch ch.Type {
		case "http", "tcp", "ssh":
		default:
			return fmt.Errorf("check %q: unknown type %q (want http, tcp or ssh)", ch.Name, ch.Type)
		}
		if seen[ch.Name] {
			return fmt.Errorf("check %q: duplicate name", ch.Name)
		}
		seen[ch.Name] = true
		for _, d := range []struct{ field, value string }{
			{"interval", ch.Interval},
			{"timeout", ch.Timeout},
		} {
			parsed, err := time.ParseDuration(d.value)
			if err != nil {
				return fmt.Errorf("check %q: bad %s %q", ch.Name, d.field, d.value)
			}
			if parsed <= 0 {
				return fmt.Errorf("check %q: %s %q must be greater than 0", ch.Name, d.field, d.value)
			}
		}
		if err := ValidateSNMPTarget(ch.SNMPEnabled, ch.SNMPHost); err != nil {
			return fmt.Errorf("check %q: %w", ch.Name, err)
		}
	}
	return nil
}
