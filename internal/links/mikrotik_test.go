package links

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/github"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/internal/store"
)

// --- router panels and the device acknowledge flow (PLAN.md §6) ------------

// seedDevices runs one poll against the fixtures double so the devices
// table holds the fixture leases (resetTables wipes them between tests).
func seedDevices(t *testing.T) {
	t.Helper()
	testPoller.PollOnce(context.Background())
}

func TestIndexRendersRouterPanels(t *testing.T) {
	resetTables(t)
	seedDevices(t)

	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("index = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Internet", "Wifi clients", "New devices",
		"Mbit/s",                             // the rate panel rendered with data
		"203.0.113.42",                       // the public IP (CIDR prefix stripped)
		"TV box",                             // lease comment won the name resolution
		"laptop-alice",                       // host-name fallback
		"aa:bb:cc:dd:ee:03",                  // no lease → MAC name
		"/api/devices/aa:bb:cc:dd:ee:01/ack", // the ack form action
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index does not contain %q", want)
		}
	}
	if strings.Contains(body, "Router health") {
		t.Error("index still shows the removed Router health panel")
	}
	// The wifi rows are sorted by name: "TV box" (T) before "aa:…" (a)
	// before "laptop-alice" (l)? No — sorted: "TV box", "aa:bb:cc:dd:ee:03",
	// "laptop-alice". Check the order of first appearances in the wifi panel;
	// the new devices panel before it has the same names.
	_, wifi, _ := strings.Cut(body, `<section class="nc-panel router-wifi"`)
	tv := strings.Index(wifi, "TV box")
	mac := strings.Index(wifi, "aa:bb:cc:dd:ee:03")
	laptop := strings.Index(wifi, "laptop-alice")
	if !(0 <= tv && tv < mac && mac < laptop) {
		t.Errorf("wifi rows not sorted by name: TV box@%d mac@%d laptop@%d", tv, mac, laptop)
	}
	// The count is in the heading, not a tile (phase 7 owns tiles).
	if !strings.Contains(body, `<span class="nc-muted">3</span>`) {
		t.Error("wifi heading does not show the client count")
	}
	// The phase-7 chart slot stays a comment; the placeholder text is gone.
	if strings.Contains(body, "arrive in later") {
		t.Error("placeholder text still promises router panels")
	}
}

func TestAckDeviceFlow(t *testing.T) {
	resetTables(t)
	seedDevices(t)

	// Uppercase MAC in the path: the handler normalizes it.
	rec := postForm(t, "/api/devices/AA:BB:CC:DD:EE:01/ack", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("ack = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Errorf("ack redirect = %q, want / (PRG)", loc)
	}
	// The device left the new list; the others stayed.
	devices, err := listNewDevices(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("new devices after ack = %d, want 2: %+v", len(devices), devices)
	}
	for _, d := range devices {
		if d == "aa:bb:cc:dd:ee:01" {
			t.Error("acknowledged device still new")
		}
	}
	// And the page no longer offers its ack form.
	body := get(t, "/").Body.String()
	if strings.Contains(body, "/api/devices/aa:bb:cc:dd:ee:01/ack") {
		t.Error("acknowledged device still listed on the index")
	}
}

func TestAckDeviceCrossOriginRejected(t *testing.T) {
	resetTables(t)
	seedDevices(t)

	req := httptest.NewRequest(http.MethodPost, "/api/devices/aa:bb:cc:dd:ee:01/ack", nil)
	req.Header.Set("Origin", "http://evil.example") // cross-origin
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin ack = %d, want 403", rec.Code)
	}
	devices, err := listNewDevices(t)
	if err != nil || len(devices) != 3 {
		t.Fatalf("device changed by cross-origin POST: %d devices, err %v", len(devices), err)
	}
}

func TestAckDeviceUnknownOrMalformedMAC(t *testing.T) {
	resetTables(t)
	seedDevices(t)

	// Valid format, no such device → 404.
	if rec := postForm(t, "/api/devices/aa:bb:cc:dd:ee:99/ack", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown MAC = %d, want 404", rec.Code)
	}
	// Malformed → 400 (the route is public; garbage never reaches the DB).
	for _, bad := range []string{"not-a-mac", "aa:bb:cc:dd:ee", "aa-bb-cc-dd-ee-01"} {
		if rec := postForm(t, "/api/devices/"+bad+"/ack", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("bad MAC %q = %d, want 400", bad, rec.Code)
		}
	}
}

func TestIndexUnreachableRouterDegrades(t *testing.T) {
	resetTables(t)
	// A closed server: every poll fails, the error is remembered, and the
	// index still renders 200 with "router unreachable" (§6).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := srv.URL
	srv.Close()

	poller := mikrotik.NewPoller(testPool, &config.Config{Mikrotik: config.Mikrotik{
		BaseURL: deadURL, User: "u", Password: "p",
		WANInterface: "ether1", WiFiSource: "wifi", PollInterval: "10s",
	}})
	poller.PollOnce(context.Background())

	mux := http.NewServeMux()
	Register(mux, testPool, &config.Config{}, poller, github.NewPoller(config.GitHub{}), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("index with unreachable router = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Router unreachable") {
		t.Error("index does not report the unreachable router")
	}
	lastErr := poller.LastErr()
	// The remembered error reaches the page (html/template escapes the
	// quotes in it, so match the unescaped tail).
	if lastErr == "" || !strings.Contains(lastErr, "connection refused") ||
		!strings.Contains(body, "connection refused") {
		t.Error("index does not show the remembered poll error")
	}
}

// listNewDevices reads the devices table through the store (the same query
// the panel uses).
func listNewDevices(t *testing.T) ([]string, error) {
	t.Helper()
	devs, err := store.ListNewDevices(context.Background(), testPool)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(devs))
	for _, d := range devs {
		out = append(out, d.MAC)
	}
	return out, nil
}
