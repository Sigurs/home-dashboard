package config

import (
	"strings"
	"testing"
)

func TestLoadSNMP(t *testing.T) {
	const db = "database_url: \"postgres://x\"\n"
	tests := []struct {
		name, yaml string
		wantErr    string // "" means loading succeeds
		configured bool
	}{
		{"missing section", db, "", false},
		{"variables expand to empty", db + `snmp: {username: "${NO_SUCH_VAR}", auth_passphrase: "${NO_SUCH_VAR}", priv_passphrase: "${NO_SUCH_VAR}"}`, "", false},
		{"complete", db + `snmp: {username: "u", auth_passphrase: "secret-one", priv_passphrase: "secret-two"}`, "", true},
		{"complete with sha", db + `snmp: {username: "u", auth_protocol: "sha", auth_passphrase: "secret-one", priv_passphrase: "secret-two"}`, "", true},
		{"missing priv", db + `snmp: {username: "u", auth_passphrase: "secret-one"}`, "snmp.priv_passphrase", false},
		{"missing auth", db + `snmp: {username: "u", priv_passphrase: "secret-two"}`, "snmp.auth_passphrase", false},
		{"missing username", db + `snmp: {auth_passphrase: "secret-one", priv_passphrase: "secret-two"}`, "snmp.username", false},
		{"short passphrase", db + `snmp: {username: "u", auth_passphrase: "secret7", priv_passphrase: "secret-two"}`, "snmp.auth_passphrase", false},
		{"unknown protocol", db + `snmp: {username: "u", auth_protocol: "md5", auth_passphrase: "secret-one", priv_passphrase: "secret-two"}`, "snmp.auth_protocol", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(writeConfig(t, tt.yaml))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), "secret") {
					t.Errorf("err = %v contains a passphrase", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.SNMP.Configured() != tt.configured {
				t.Errorf("Configured() = %v, want %v", cfg.SNMP.Configured(), tt.configured)
			}
		})
	}
}

func TestLoadCheckSNMP(t *testing.T) {
	load := func(extra string) (*Config, error) {
		return Load(writeConfig(t, `database_url: "postgres://x"
checks:
  - {name: "NAS", type: tcp, target: "nas.lan:22"`+extra+`}`))
	}
	// A host alone does not switch SNMP on.
	cfg, err := load(`, snmp_host: "nas.lan"`)
	if err != nil || cfg.Checks[0].SNMPEnabled || cfg.Checks[0].SNMPHost != "nas.lan" {
		t.Errorf("host only: %+v, err %v; want the host with SNMP off", cfg, err)
	}
	cfg, err = load(`, snmp_enabled: true, snmp_host: "nas.lan"`)
	if err != nil || !cfg.Checks[0].SNMPEnabled {
		t.Errorf("enabled: %+v, err %v; want SNMP on", cfg, err)
	}
	for _, extra := range []string{`, snmp_host: "http://nas.lan"`, `, snmp_enabled: true`} {
		if _, err := load(extra); err == nil || !strings.Contains(err.Error(), `check "NAS"`) {
			t.Errorf("%s: err = %v, want it to name the check", extra, err)
		}
	}
}

func TestValidateSNMPTarget(t *testing.T) {
	for _, host := range []string{"nas.lan", "nas.lan:1161", "192.168.1.5", "[fd00::1]:161", "fd00::1"} {
		if err := ValidateSNMPTarget(true, host); err != nil {
			t.Errorf("%q rejected: %v", host, err)
		}
	}
	for _, host := range []string{"http://nas.lan/", "nas.lan:99999", "nas.lan:0", "nas.lan:", ":161", "nas.lan/x", "nas lan", "-x"} {
		if ValidateSNMPTarget(true, host) == nil || ValidateSNMPTarget(false, host) == nil {
			t.Errorf("%q accepted", host)
		}
	}
	if err := ValidateSNMPTarget(false, ""); err != nil {
		t.Errorf("off without a host rejected: %v", err)
	}
	if ValidateSNMPTarget(true, "") == nil {
		t.Error("on without a host accepted")
	}
	if host, port, err := SplitSNMPHost("[fd00::1]:1161"); host != "fd00::1" || port != 1161 || err != nil {
		t.Errorf("SplitSNMPHost = %q %d %v", host, port, err)
	}
	if _, port, _ := SplitSNMPHost("nas.lan"); port != 161 {
		t.Errorf("default port = %d, want 161", port)
	}
}
