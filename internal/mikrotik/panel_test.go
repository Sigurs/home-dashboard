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

func TestParseTemperatureVariableName(t *testing.T) {
	// The health temperature name varies by device (field reference): match
	// on the substring, never a fixed name.
	got := parseTemperature([]HealthEntry{
		{Name: "voltage", Value: "24.4", Type: "V"},
		{Name: "board-temperature1", Value: "43", Type: "C"},
	})
	if got != "43 °C" {
		t.Errorf("temperature = %q, want %q", got, "43 °C")
	}
	if parseTemperature([]HealthEntry{{Name: "voltage", Value: "24.4", Type: "V"}}) != "" {
		t.Error("temperature found where none exists")
	}
	if parseTemperature(nil) != "" {
		t.Error("temperature found in empty health list")
	}
}

func TestFormatUptime(t *testing.T) {
	cases := map[string]string{
		"1d7h44m20s": "1d 7h 44m",  // seconds dropped once days are present
		"7h44m20s":   "7h 44m 20s", // under a day: seconds kept
		"43s":        "43s",
		"3h25m10s":   "3h 25m 10s",
		"1w2d":       "1w 2d",
		"":           "—",
		"garbage":    "garbage", // unparseable → shown as-is
		"12":         "12",      // trailing digits without a unit → as-is
	}
	for in, want := range cases {
		if got := formatUptime(in); got != want {
			t.Errorf("formatUptime(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatBytesRawByteCounts(t *testing.T) {
	// The REST memory fields are raw byte-count strings (field reference).
	cases := map[int64]string{
		687116288:              "655.3 MiB",
		123:                    "123 B",
		2048:                   "2.0 KiB",
		3 * 1024 * 1024 * 1024: "3.0 GiB",
	}
	for n, want := range cases {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
	if got := memoryText("687116288", "1073741824"); got != "655.3 MiB / 1.0 GiB" {
		t.Errorf("memoryText = %q", got)
	}
	if got := memoryText("not-a-number", "1024"); got != "—" {
		t.Errorf("memoryText with garbage = %q, want —", got)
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
