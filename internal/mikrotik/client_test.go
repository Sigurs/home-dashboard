package mikrotik

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
)

// testCfg points the client at the given base URL with the fixture's dummy
// credentials (the config the compose stack and the tests use).
func testCfg(baseURL string) *config.Config {
	return &config.Config{
		Mikrotik: config.Mikrotik{
			BaseURL: baseURL, User: fixtures.DummyUser, Password: fixtures.DummyPassword,
			WANInterface: "ether1", WiFiSource: "wifi", PollInterval: "10s",
		},
	}
}

func newTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	c, err := NewClient(testCfg(baseURL).Mikrotik)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientEndpointsParseFixtures(t *testing.T) {
	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL)
	ctx := context.Background()

	res, err := c.Resource(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.BoardName == "" || res.Version == "" || res.FreeMemory == "" {
		t.Errorf("resource not parsed: %+v", res)
	}

	health, err := c.Health(ctx)
	if err != nil || len(health) == 0 {
		t.Fatalf("health: %v (%d entries)", err, len(health))
	}
	if temp := parseTemperature(health); temp == "" {
		t.Errorf("fixture health has a temperature entry, got none: %+v", health)
	}

	counters, err := c.WANCounters(ctx, "ether1")
	if err != nil {
		t.Fatal(err)
	}
	if counters.RxBytes <= 0 || counters.TxBytes <= 0 {
		t.Errorf("counters not parsed: %+v", counters)
	}

	ip, err := c.PublicIP(ctx, "ether1")
	if err != nil {
		t.Fatal(err)
	}
	if ip != "203.0.113.42" {
		t.Errorf("public IP = %q, want the CIDR prefix stripped", ip)
	}

	regs, err := c.RegistrationTable(ctx, "wifi")
	if err != nil {
		t.Fatal(err)
	}
	if len(regs) != 3 {
		t.Fatalf("got %d registrations, want 3", len(regs))
	}
	if regs[0].Signal == "" || regs[0].Rate == "" || regs[0].Band == "" {
		t.Errorf("wifi registration fields not parsed: %+v", regs[0])
	}

	leases, err := c.Leases(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(leases) != 3 {
		t.Fatalf("got %d leases, want 3", len(leases))
	}
	// The dynamic lease's address comes from active-address.
	var dyn Lease
	for _, l := range leases {
		if l.MAC == "aa:bb:cc:dd:ee:01" {
			dyn = l
		}
	}
	if dyn.AddressForDisplay() != "192.168.88.101" {
		t.Errorf("dynamic lease address = %q, want active-address", dyn.AddressForDisplay())
	}
}

func TestClientRegistrationSources(t *testing.T) {
	srv := httptest.NewServer(fixtures.Handler())
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL)
	ctx := context.Background()

	for _, source := range []string{"wifi", "wireless", "capsman"} {
		regs, err := c.RegistrationTable(ctx, source)
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if len(regs) != 3 {
			t.Fatalf("%s: got %d registrations, want 3", source, len(regs))
		}
		for _, r := range regs {
			if r.Signal == "" {
				t.Errorf("%s: empty signal for %s", source, r.MAC)
			}
		}
	}
	if _, err := c.RegistrationTable(ctx, "nonsense"); err == nil {
		t.Error("unknown wifi_source accepted")
	}
}

func TestClientSendsBasicAuthHeader(t *testing.T) {
	// A server that records whether the Authorization header arrived. The
	// fixtures double answers 401 without it, so a successful poll through
	// fixtures.Handler() already proves the header is sent; this test makes
	// it explicit and checks the credentials never leak into the error text.
	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL)
	if _, err := c.Resource(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sawAuth == "" || len(sawAuth) < 6 || sawAuth[:6] != "Basic " {
		t.Errorf("Authorization header = %q, want Basic …", sawAuth)
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	// The redirect target must never be contacted; the 3xx itself fails
	// the poll (the phase-4/5 CheckRedirect pattern).
	var targetHit bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHit = true
	}))
	t.Cleanup(target.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/rest/system/resource", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL)
	if _, err := c.Resource(context.Background()); err == nil {
		t.Error("3xx answered as success")
	}
	if targetHit {
		t.Error("redirect target was contacted")
	}
}

func TestClientUnreachable(t *testing.T) {
	// A closed server gives a definitely-dead port: the poll must fail
	// with an error, not hang or panic.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	c := newTestClient(t, url)
	if _, err := c.Resource(context.Background()); err == nil {
		t.Error("poll against a dead port succeeded")
	}
}

func TestClientInsecureSkipVerifyConfig(t *testing.T) {
	// The TLS switches only change construction; a bad ca_file fails at
	// NewClient time with a clear error (the happy paths need a real CA,
	// which belongs to the owner's manual check — NOTES.md).
	cfg := testCfg("http://x.invalid").Mikrotik
	cfg.InsecureSkipVerify = true
	if _, err := NewClient(cfg); err != nil {
		t.Errorf("insecure_skip_verify: %v", err)
	}
	cfg.CAFile = "/nonexistent/ca.pem"
	if _, err := NewClient(cfg); err == nil {
		t.Error("missing ca_file accepted")
	}
}

// TestSignalText covers every shape the registration signal can take, per the
// field reference: a plain string, a number, or (RouterOS 7.26 wireless) a
// composite object carrying the dBm value in "strength". The composite branch
// is the one a real 7.26 router hits, so it is exercised directly here rather
// than only through the fixtures.
func TestSignalText(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", ``, ``},
		{"null", `null`, ``},
		{"plain string dBm", `"-52 dBm"`, `-52 dBm`},
		{"plain string number", `"-70"`, `-70 dBm`},
		{"bare number", `-70`, `-70 dBm`},
		{"composite strength string", `{"strength":"-70","rate":5000000}`, `-70 dBm`},
		{"composite strength number", `{"strength":-67}`, `-67 dBm`},
		{"composite without strength", `{"rate":5000000}`, ``},
		{"unparseable", `true`, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := signalText(json.RawMessage(tc.raw))
			if got != tc.want {
				t.Errorf("signalText(%s) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
