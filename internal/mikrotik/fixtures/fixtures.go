// Package fixtures serves fake MikroTik REST API, spot-hinta.fi API and GitHub API
// responses for local testing (PLAN.md §2/§10): cmd/mockapi serves them as
// the compose test double, and the dashboard's tests serve the SAME package
// from httptest — one source of truth for both.
//
// Nothing here ever touches a real router or the real price API. There are
// no wall-clock literals either (PLAN.md §0): the WAN byte counters are
// derived from the elapsed time since the handler was built, so rates move
// between polls, and the prices are generated around "today" in
// Europe/Helsinki at request time.
package fixtures

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	// time/tzdata embeds the timezone database so Europe/Helsinki resolves
	// in the distroless mockapi image, which has no system zoneinfo.
	_ "time/tzdata"
)

// Dummy credentials for the local test double. The double accepts ANY
// credentials as long as a Basic auth header is present (recorded choice);
// these are what config.compose.yaml uses. They protect nothing (PLAN.md §0).
const (
	DummyUser     = "dashboard"
	DummyPassword = "dummy"
)

// PublicIPFixture is the WAN address the double reports — CIDR form, like
// the real /rest/ip/address. 203.0.113.0/24 is TEST-NET-3, reserved for
// documentation, so no real address ever appears in fixtures.
const PublicIPFixture = "203.0.113.42/24"

// Counter rates, so the traffic-rate maths has something to chew on: rx
// 100 Mbit/s (12.5 MB/s) and tx 10 Mbit/s (1.25 MB/s), both linear in the
// elapsed time since Handler().
const (
	rxBytesPerMS = 12500
	txBytesPerMS = 1250
	rxBaseBytes  = 1_000_000_000
)

// Handler returns the fixture server: the MikroTik REST endpoints under
// /rest/... (Basic auth header required, any credentials) and the spot-price
// endpoint at /TodayAndDayForward (no auth, like the real API).
func Handler() http.Handler {
	start := time.Now()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		// The /rest/... endpoints require a Basic auth header (the real
		// router answers 401 without one); any credentials are accepted.
		// /TodayAndDayForward needs none, like the real API.
		if strings.HasPrefix(path, "/rest/") &&
			!strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
			w.Header().Set("WWW-Authenticate", `Basic realm="mockapi"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if path == "/graphql" || strings.HasPrefix(path, "/repos/") {
			serveGitHub(w, r)
			return
		}
		switch path {
		case "/TodayAndDayForward":
			writeJSON(w, prices(nowHelsinki()))
		case "/rest/system/resource":
			writeJSON(w, resource(start))
		case "/rest/system/health":
			writeJSON(w, health())
		case "/rest/interface":
			writeJSON(w, interfaces(start))
		case "/rest/ip/address":
			writeJSON(w, addresses())
		case "/rest/interface/wifi/registration-table":
			writeJSON(w, wifiRegistrations())
		case "/rest/interface/wireless/registration-table":
			writeJSON(w, wirelessRegistrations())
		case "/rest/caps-man/registration-table":
			writeJSON(w, capsmanRegistrations())
		case "/rest/ip/dhcp-server/lease":
			writeJSON(w, leases())
		default:
			http.NotFound(w, r)
		}
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The response is tiny and built in memory; a failure here means
		// the client went away mid-write.
		return
	}
}

// nowHelsinki is "today" in the display timezone (§2), for the price
// generation.
func nowHelsinki() time.Time {
	loc, err := time.LoadLocation("Europe/Helsinki")
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc)
}

// resource is /rest/system/resource: every value a STRING (the field
// reference), including the raw byte-count memory values. cpu-load and
// free-memory vary gently with the elapsed time so a live page visibly moves.
func resource(start time.Time) map[string]string {
	elapsed := time.Since(start)
	total := int64(256) * 1024 * 1024
	free := total/2 + int64(elapsed.Seconds()/30)%8*4*1024*1024
	cpu := 5 + int(elapsed.Seconds()/10)%20
	return map[string]string{
		"board-name":   "hAP ax^2",
		"version":      "7.26",
		"uptime":       "1d7h44m20s",
		"cpu-load":     fmt.Sprintf("%d", cpu),
		"free-memory":  fmt.Sprintf("%d", free),
		"total-memory": fmt.Sprintf("%d", total),
	}
}

// health is /rest/system/health: a {name, value, type} list. The temperature
// entry deliberately uses a device-specific name ("board-temperature1") so
// the client's name matching is never tested against a hardcoded name.
func health() []map[string]string {
	return []map[string]string{
		{"name": "board-temperature1", "value": "43", "type": "C"},
		{"name": "voltage", "value": "24.4", "type": "V"},
	}
}

// interfaces is /rest/interface?name=ether1: the WAN byte counters, rising
// linearly with the elapsed time since Handler() (PLAN.md §10: "byte counters
// go up over time so the rates move"). REST answers every value as a string.
func interfaces(start time.Time) []map[string]string {
	ms := time.Since(start).Milliseconds()
	return []map[string]string{{
		".id":     "*1",
		"name":    "ether1",
		"rx-byte": fmt.Sprintf("%d", rxBaseBytes+ms*rxBytesPerMS),
		"tx-byte": fmt.Sprintf("%d", ms*txBytesPerMS),
	}}
}

// addresses is /rest/ip/address?interface=ether1: CIDR form, like the real
// menu (the client strips the prefix for display).
func addresses() []map[string]string {
	return []map[string]string{{
		".id":       "*8A2C1B04",
		"address":   PublicIPFixture,
		"network":   "203.0.113.0/24",
		"interface": "ether1",
	}}
}

// The three wireless clients the registration fixtures describe. MACs are
// lowercase, colon-separated, like RouterOS answers them.
var regClients = []struct{ mac, ssid, band, uptime, signal, rate string }{
	{"aa:bb:cc:dd:ee:01", "Home", "5GHz", "3h25m10s", "-52", "866000000"},
	{"aa:bb:cc:dd:ee:02", "Home", "2.4GHz", "1d2h3m", "-70", "58000000"},
	{"aa:bb:cc:dd:ee:03", "Guest", "2.4GHz", "43s", "-80", "6000000"},
}

// wifiRegistrations is /rest/interface/wifi/registration-table (wifiwave2):
// signal/tx-rate/band/uptime fields per the field reference.
func wifiRegistrations() []map[string]string {
	out := make([]map[string]string, 0, len(regClients))
	for _, c := range regClients {
		out = append(out, map[string]string{
			".id":           "*A1" + c.mac[9:],
			"mac-address":   c.mac,
			"interface":     "wlan1",
			"ssid":          c.ssid,
			"uptime":        c.uptime,
			"signal":        c.signal,
			"tx-rate":       c.rate,
			"band":          c.band,
			"auth-type":     "wpa2",
			"dhcp-hostname": "",
		})
	}
	return out
}

// wirelessRegistrations is /rest/interface/wireless/registration-table
// (legacy wireless package): signal-strength and unit-carrying tx-rate, no
// band field.
func wirelessRegistrations() []map[string]string {
	out := make([]map[string]string, 0, len(regClients))
	for _, c := range regClients {
		out = append(out, map[string]string{
			".id":             "*B1" + c.mac[9:],
			"mac-address":     c.mac,
			"interface":       "wlan1",
			"uptime":          c.uptime,
			"signal-strength": c.signal,
			"tx-rate":         "48 Mbps",
			"rx-rate":         "48 Mbps",
			"last-ip":         "192.168.88.10" + c.mac[9:],
		})
	}
	return out
}

// capsmanRegistrations is /rest/caps-man/registration-table: the signal
// lives in tx-signal/rx-signal (the client uses rx-signal), no band field.
func capsmanRegistrations() []map[string]string {
	out := make([]map[string]string, 0, len(regClients))
	for _, c := range regClients {
		out = append(out, map[string]string{
			".id":         "*C1" + c.mac[9:],
			"mac-address": c.mac,
			"interface":   "cap1",
			"ssid":        c.ssid,
			"radio-name":  "radio1",
			"uptime":      c.uptime,
			"tx-signal":   "-60",
			"rx-signal":   c.signal,
			"tx-rate":     "48 Mbps",
			"rx-rate":     "48 Mbps",
			"last-ip":     "192.168.88.10" + c.mac[9:],
		})
	}
	return out
}

// leases is /rest/ip/dhcp-server/lease: two dynamic leases (assigned IP in
// active-address — the field reference correction — one with a comment, one
// with only a host-name) and one static lease (address set, no registration
// entry: a wired device). MAC …:03 has a registration but NO lease, so the
// wifi panel exercises the MAC fallback naming.
func leases() []map[string]string {
	return []map[string]string{
		{
			".id":                "*10",
			"mac-address":        "aa:bb:cc:dd:ee:01",
			"active-address":     "192.168.88.101",
			"active-mac-address": "aa:bb:cc:dd:ee:01",
			"host-name":          "tvbox",
			"comment":            "TV box",
			"status":             "bound",
			"flags":              "D",
		},
		{
			".id":                "*11",
			"mac-address":        "aa:bb:cc:dd:ee:02",
			"active-address":     "192.168.88.102",
			"active-mac-address": "aa:bb:cc:dd:ee:02",
			"host-name":          "laptop-alice",
			"status":             "bound",
			"flags":              "D",
		},
		{
			".id":         "*12",
			"mac-address": "aa:bb:cc:dd:ee:04",
			"address":     "192.168.88.10",
			"host-name":   "nas",
			"status":      "bound",
		},
	}
}

// prices generates the /TodayAndDayForward body at request time (PLAN.md
// §0: no committed wall-clock literals): 192 fifteen-minute slots from local
// midnight today (today + tomorrow, like the real API), EUR/kWh no-VAT on a
// sine wave between 2 and 8 cents, DateTime as RFC3339 with the real
// Helsinki offsets.
func prices(now time.Time) []map[string]any {
	// Local midnight today; Add steps whole instants, so a
	// daylight-saving boundary stays correct.
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	out := make([]map[string]any, 0, 192)
	for i := 0; i < 192; i++ {
		at := today.Add(time.Duration(i) * 15 * time.Minute)
		eurKWh := 0.05 + 0.03*math.Sin(2*math.Pi*float64(i)/96)
		out = append(out, map[string]any{
			"Rank":         192 - i,
			"DateTime":     at.Format(time.RFC3339),
			"PriceNoTax":   math.Round(eurKWh*1e5) / 1e5,
			"PriceWithTax": math.Round(eurKWh*1.255*1e5) / 1e5,
		})
	}
	return out
}
