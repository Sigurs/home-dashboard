package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
)

// SNMP holds the SNMPv3 credentials shared by every polled host (openspec
// change snmp-host-metrics). They only make polling possible; which hosts
// are polled is decided per check.
type SNMP struct {
	Username       string `yaml:"username"`
	AuthProtocol   string `yaml:"auth_protocol"` // "sha256" or "sha"
	AuthPassphrase string `yaml:"auth_passphrase"`
	PrivPassphrase string `yaml:"priv_passphrase"`
}

// Configured reports whether credentials are set. validate has already
// rejected partly filled ones.
func (s SNMP) Configured() bool {
	return s.Username != ""
}

// validate never puts a passphrase in an error: the error is logged.
func (s SNMP) validate() error {
	if s.AuthProtocol != "sha256" && s.AuthProtocol != "sha" {
		return fmt.Errorf("snmp.auth_protocol: must be sha256 or sha, got %q", s.AuthProtocol)
	}
	if s.Username == "" && s.AuthPassphrase == "" && s.PrivPassphrase == "" {
		return nil // not configured
	}
	if s.Username == "" {
		return errors.New("snmp.username is required when a passphrase is set")
	}
	for _, p := range []struct{ key, value string }{
		{"snmp.auth_passphrase", s.AuthPassphrase},
		{"snmp.priv_passphrase", s.PrivPassphrase},
	} {
		// SNMPv3 agents refuse passphrases under 8 characters (RFC 3414).
		if len(p.value) < 8 {
			return fmt.Errorf("%s: must be at least 8 characters", p.key)
		}
	}
	return nil
}

var hostnameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,252}$`)

// SplitSNMPHost splits "host" or "host:port" (default port 161) and rejects
// anything else, such as URLs.
func SplitSNMPHost(s string) (host string, port uint16, err error) {
	host, port = s, 161
	if h, p, splitErr := net.SplitHostPort(s); splitErr == nil {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return "", 0, fmt.Errorf("SNMP host %q: the port must be 1-65535", s)
		}
		host, port = h, uint16(n)
	}
	if _, err := netip.ParseAddr(host); err != nil && !hostnameRE.MatchString(host) {
		return "", 0, fmt.Errorf("SNMP host %q: must be a host or host:port", s)
	}
	return host, port, nil
}

// ValidateSNMPTarget checks a check's SNMP switch and host together. The
// host may be empty only while the switch is off.
func ValidateSNMPTarget(enabled bool, host string) error {
	if host == "" {
		if enabled {
			return errors.New("SNMP metrics need an SNMP host")
		}
		return nil
	}
	_, _, err := SplitSNMPHost(host)
	return err
}
