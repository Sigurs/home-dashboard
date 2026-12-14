// Package mikrotik is the router integration (PLAN.md §6): a read-only REST
// client, a poller that turns the answers into traffic rates, wan_samples
// rows and device bookkeeping, and the data for the four router panels.
//
// The field names follow the verified REST field reference
// (/tmp/opencode/mikrotik-rest-fields.md), which corrects PLAN.md's guesses
// where they disagree; each correction is recorded in NOTES.md.
package mikrotik

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
)

const (
	// clientTimeout bounds every request (§6: "client timeout is 5 s").
	clientTimeout = 5 * time.Second
	// maxResponseBytes caps a response body before parsing — the same
	// bounds check the electricity fetcher uses.
	maxResponseBytes = 1 << 20
)

// Client talks to one router over its REST API. Read-only by construction:
// the only requests it can make are GETs against the configured base URL
// plus the fixed endpoint paths below.
type Client struct {
	baseURL  string
	user     string
	password string
	http     *http.Client
}

// NewClient builds the client from the mikrotik config: Basic auth from the
// configured user/password, TLS per ca_file OR insecure_skip_verify (default
// false — plain verification; an explicit ca_file wins when both are set).
func NewClient(cfg config.Mikrotik) (*Client, error) {
	transport := &http.Transport{}
	switch {
	case cfg.CAFile != "":
		// An explicit CA is the more specific intent and wins when both
		// are set. Trust the system roots PLUS the configured CA, so a
		// router certificate signed by the home CA verifies.
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("mikrotik: reading ca_file: %w", err)
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("mikrotik: ca_file %q contains no certificates", cfg.CAFile)
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	case cfg.InsecureSkipVerify:
		// §6 opt-in, e.g. for a router with a self-signed certificate.
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
	}
	return &Client{
		baseURL:  strings.TrimSuffix(cfg.BaseURL, "/"),
		user:     cfg.User,
		password: cfg.Password,
		http: &http.Client{
			Timeout:   clientTimeout,
			Transport: transport,
			// Never follow redirects (§6: read-only GETs to the
			// configured host only) — the phase-4/5 pattern.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// get performs one GET against baseURL+path and decodes the JSON body into
// out. The Basic-auth header is set on every request (req.SetBasicAuth is
// the stdlib base64 construction); credentials are never logged.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("mikrotik: building request: %w", err)
	}
	req.SetBasicAuth(c.user, c.password)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mikrotik: %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mikrotik: %s answered %s", path, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("mikrotik: reading %s: %w", path, err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("mikrotik: parsing %s: %w", path, err)
	}
	return nil
}

// flexInt is a JSON integer that may arrive as a number OR a numeric string:
// REST answers every value as a string, the field reference shows numbers —
// accept both.
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	*f = flexInt(n)
	return err
}

// Resource is one /rest/system/resource answer. All fields are strings,
// including the raw byte-count memory values ("687116288") — the field
// reference correction to PLAN.md's guessed "123.4Mi" form.
type Resource struct {
	BoardName   string `json:"board-name"`
	Version     string `json:"version"`
	Uptime      string `json:"uptime"`
	CPULoad     string `json:"cpu-load"`
	FreeMemory  string `json:"free-memory"`
	TotalMemory string `json:"total-memory"`
}

// Resource fetches /rest/system/resource (single object).
func (c *Client) Resource(ctx context.Context) (Resource, error) {
	var r Resource
	err := c.get(ctx, "/rest/system/resource", nil, &r)
	return r, err
}

// HealthEntry is one /rest/system/health item. The temperature entry's name
// varies by device (temperature, cpu-temperature, board-temperatureN, …),
// so callers match on the name, never on a fixed one.
type HealthEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Type  string `json:"type"`
}

// Health fetches /rest/system/health. Boards without sensors answer []; the
// x86/CHR menu answers a single object instead of a list — both decode to an
// empty result rather than an error (the panel omits the temperature row).
func (c *Client) Health(ctx context.Context) ([]HealthEntry, error) {
	var raw json.RawMessage
	if err := c.get(ctx, "/rest/system/health", nil, &raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(trimmed, "[") {
		return nil, nil // a single object: no sensor list on this device
	}
	var out []HealthEntry
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("mikrotik: parsing /rest/system/health: %w", err)
	}
	return out, nil
}

// Counters are the WAN interface byte counters (rx-byte/tx-byte).
type Counters struct {
	RxBytes int64
	TxBytes int64
}

// WANCounters fetches /rest/interface?name=<iface> and returns the first
// entry's counters. The reply is an array (empty when the interface name
// matches nothing).
func (c *Client) WANCounters(ctx context.Context, iface string) (Counters, error) {
	q := url.Values{"name": []string{iface}}
	var rows []struct {
		RxByte flexInt `json:"rx-byte"`
		TxByte flexInt `json:"tx-byte"`
	}
	if err := c.get(ctx, "/rest/interface", q, &rows); err != nil {
		return Counters{}, err
	}
	if len(rows) == 0 {
		return Counters{}, fmt.Errorf("mikrotik: interface %q not found", iface)
	}
	return Counters{RxBytes: int64(rows[0].RxByte), TxBytes: int64(rows[0].TxByte)}, nil
}

// PublicIP fetches /rest/ip/address?interface=<iface> and returns the first
// address with its CIDR prefix stripped ("203.0.113.42/24" → "203.0.113.42").
func (c *Client) PublicIP(ctx context.Context, iface string) (string, error) {
	q := url.Values{"interface": []string{iface}}
	var rows []struct {
		Address string `json:"address"`
	}
	if err := c.get(ctx, "/rest/ip/address", q, &rows); err != nil {
		return "", err
	}
	if len(rows) == 0 || rows[0].Address == "" {
		return "", fmt.Errorf("mikrotik: no address on interface %q", iface)
	}
	// Strip the CIDR prefix for display ("203.0.113.42/24" → "203.0.113.42").
	addr := rows[0].Address
	if i := strings.IndexByte(addr, '/'); i >= 0 {
		addr = addr[:i]
	}
	return addr, nil
}

// RegEntry is one registration-table client, normalized across the three
// wifi sources: Signal and Rate are display-ready strings, Band is empty
// when the source provides no band field.
type RegEntry struct {
	MAC    string
	Signal string
	Rate   string
	Uptime string
	Band   string
}

// RegistrationTable fetches the registration table for the configured
// wifi_source and maps its per-source fields (the field reference: the
// signal lives in different fields per source):
//
//	wifi     → /rest/interface/wifi/registration-table:      signal, tx-rate, uptime, band
//	wireless → /rest/interface/wireless/registration-table:  signal-strength, tx-rate, uptime (no band)
//	capsman  → /rest/caps-man/registration-table:            rx-signal, tx-rate, uptime (no band)
func (c *Client) RegistrationTable(ctx context.Context, source string) ([]RegEntry, error) {
	var path string
	switch source {
	case "wifi":
		path = "/rest/interface/wifi/registration-table"
	case "wireless":
		path = "/rest/interface/wireless/registration-table"
	case "capsman":
		path = "/rest/caps-man/registration-table"
	default:
		return nil, fmt.Errorf("mikrotik: unknown wifi_source %q (want wifi, wireless or capsman)", source)
	}
	var rows []struct {
		MAC            string          `json:"mac-address"`
		Signal         json.RawMessage `json:"signal"`          // wifi: dBm
		SignalStrength json.RawMessage `json:"signal-strength"` // wireless: dBm or a composite object
		RxSignal       json.RawMessage `json:"rx-signal"`       // capsman: dBm
		TxRate         string          `json:"tx-rate"`
		Uptime         string          `json:"uptime"`
		Band           string          `json:"band"` // wifi only
	}
	if err := c.get(ctx, path, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]RegEntry, 0, len(rows))
	for _, r := range rows {
		e := RegEntry{MAC: r.MAC, Uptime: r.Uptime, Rate: rateText(r.TxRate), Band: r.Band}
		switch source {
		case "wifi":
			e.Signal = signalText(r.Signal)
		case "wireless":
			e.Signal = signalText(r.SignalStrength)
		case "capsman":
			// Recorded choice: the reference lists tx-signal AND rx-signal;
			// rx-signal is the signal of the frames the client sends.
			e.Signal = signalText(r.RxSignal)
		}
		out = append(out, e)
	}
	return out, nil
}

// Lease is one /rest/ip/dhcp-server/lease entry. Dynamic leases carry the
// assigned IP in active-address (the field reference correction); static ones
// in address.
type Lease struct {
	MAC           string `json:"mac-address"`
	Address       string `json:"address"`
	ActiveAddress string `json:"active-address"`
	Hostname      string `json:"host-name"`
	Comment       string `json:"comment"`
}

// AddressForDisplay is the lease's assigned IP: address, falling back to
// active-address for dynamic leases.
func (l Lease) AddressForDisplay() string {
	if l.Address != "" {
		return l.Address
	}
	return l.ActiveAddress
}

// Leases fetches /rest/ip/dhcp-server/lease (array).
func (c *Client) Leases(ctx context.Context) ([]Lease, error) {
	var out []Lease
	if err := c.get(ctx, "/rest/ip/dhcp-server/lease", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// rateText renders a registration rate: a numeric value (bits per second,
// the wifiwave2 form) becomes "866.0 Mbit/s"; a value already carrying a
// unit (the legacy wireless form, "48 Mbps") is shown as-is.
func rateText(s string) string {
	s = strings.TrimSpace(s)
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return fmt.Sprintf("%.1f Mbit/s", f/1e6)
	}
	return s
}

// signalText renders a registration signal as "-52 dBm". The JSON value may
// be a string, a number, or (wireless 7.26) a composite object carrying the
// dBm value in "strength" — parsed defensively, per the field reference.
func signalText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return signalFromValue(s)
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		return fmt.Sprintf("%.0f dBm", n)
	}
	var obj struct {
		Strength json.RawMessage `json:"strength"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && len(obj.Strength) > 0 {
		return signalText(obj.Strength)
	}
	return ""
}

// signalFromValue parses a signal string ("-52", "-52 dBm") into the
// display form; anything unparseable is shown as-is.
func signalFromValue(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if f, err := strconv.ParseFloat(strings.TrimSuffix(s, " dBm"), 64); err == nil {
		return fmt.Sprintf("%.0f dBm", f)
	}
	return s
}
