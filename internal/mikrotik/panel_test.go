package mikrotik

import (
	"testing"
	"time"
)

func TestJoinWiFiClientsNameResolution(t *testing.T) {
	regs := []RegEntry{
		{MAC: "aa:bb:cc:dd:ee:03", Signal: "-80 dBm", Rate: "6.0 Mbit/s", Uptime: "43s"},          // no lease → MAC name
		{MAC: "AA:BB:CC:DD:EE:02", Signal: "-70 dBm", Rate: "58.0 Mbit/s", Uptime: "1d 2h 3m"},    // lease with host-name only
		{MAC: "aa:bb:cc:dd:ee:01", Signal: "-52 dBm", Rate: "866.0 Mbit/s", Uptime: "3h 25m 10s"}, // lease with comment
	}
	leases := []Lease{
		{MAC: "aa:bb:cc:dd:ee:02", Hostname: "laptop-alice"},
		{MAC: "aa:bb:cc:dd:ee:01", Hostname: "tvbox", Comment: "TV box"},
	}
	got := joinWiFiClients(regs, leases)
	// Sorted by name, ASCII order: "TV box" (T) before "aa:…" (a) before
	// "laptop-alice" (l).
	want := []string{"TV box", "aa:bb:cc:dd:ee:03", "laptop-alice"}
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Name != w {
			t.Errorf("row %d name = %q, want %q (sorted by name)", i, got[i].Name, w)
		}
	}
	// The MAC-compare is case-insensitive (the registration above used
	// upper case for :02 and still joined).
	if got[2].MAC != "aa:bb:cc:dd:ee:02" {
		t.Errorf("MAC not normalized: %q", got[2].MAC)
	}
}

func TestFormatRate(t *testing.T) {
	if got := formatRate(100e6); got != "100.0" {
		t.Errorf("formatRate(100e6) = %q, want 100.0 (one decimal)", got)
	}
	if got := formatRate(1234567); got != "1.2" {
		t.Errorf("formatRate(1234567) = %q, want 1.2", got)
	}
}

func TestRelTime(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "just now"},
		{12 * time.Minute, "12 min ago"},
		{3 * time.Hour, "3 h ago"},
		{9 * 24 * time.Hour, "9 d ago"},
	}
	for _, c := range cases {
		if got := relTime(c.d); got != c.want {
			t.Errorf("relTime(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestValidMAC(t *testing.T) {
	for _, ok := range []string{"aa:bb:cc:dd:ee:01", "AA:BB:CC:DD:EE:01", " aa:bb:cc:dd:ee:01 "} {
		if !ValidMAC(ok) {
			t.Errorf("ValidMAC(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "aa-bb-cc-dd-ee-01", "aa:bb:cc:dd:ee", "aa:bb:cc:dd:ee:01:23", "zz:bb:cc:dd:ee:01", "not-a-mac"} {
		if ValidMAC(bad) {
			t.Errorf("ValidMAC(%q) = true, want false", bad)
		}
	}
}
