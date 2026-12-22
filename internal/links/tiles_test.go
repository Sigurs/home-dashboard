package links

import (
	"html/template"
	"strings"
	"testing"

	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/electricity"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/web"
)

// buildTiles is a pure function over the already-computed panel data, so
// the tiles are unit-tested without a database (§7).

func tileFor(t *testing.T, tiles []Tile, icon string) Tile {
	t.Helper()
	for _, tl := range tiles {
		if tl.Icon == icon {
			return tl
		}
	}
	return Tile{}
}

func TestBuildTilesFull(t *testing.T) {
	checksGroups := []checks.CheckGroup{{Checks: []checks.CheckStatus{
		{Name: "web", Status: checks.StatusUp},
		{Name: "nas", Status: checks.StatusUp},
	}}}
	elec := &electricity.Panel{HasData: true, Current: &electricity.PriceView{
		Text: "4.21", Class: electricity.ClassNormal, Label: "normal",
	}}
	mk := &mikrotik.Panel{Internet: mikrotik.Internet{
		HasData: true, RXText: "93.2", TXText: "18.4",
	}, WiFi: mikrotik.WiFi{Count: 7}}
	mk.NewDevices = append(mk.NewDevices, mikrotik.NewDevice{MAC: "aa:bb"})

	tiles := buildTiles(checksGroups, elec, mk)
	if len(tiles) != 4 {
		t.Fatalf("tiles = %+v, want 4", tiles)
	}
	if got := tileFor(t, tiles, "bolt"); got.Value != "4.21 c/kWh" || got.Class != "normal" {
		t.Errorf("price tile = %+v, want 4.21 c/kWh normal", got)
	}
	if got := tileFor(t, tiles, "globe"); !strings.Contains(got.Value, "93.2") || !strings.Contains(got.Value, "18.4") {
		t.Errorf("wan tile = %+v, want both rates", got)
	}
	if got := tileFor(t, tiles, "pulse"); got.Value != "2/2 up" || got.Sub != "all up" {
		t.Errorf("checks tile = %+v, want 2/2 up", got)
	}
	if got := tileFor(t, tiles, "wifi"); !strings.Contains(got.Value, "7") || !strings.Contains(got.Sub, "1") {
		t.Errorf("wifi tile = %+v, want 7 clients + 1 new device", got)
	}
}

func TestBuildTilesDownCheck(t *testing.T) {
	groups := []checks.CheckGroup{
		{Checks: []checks.CheckStatus{{Name: "web", Status: checks.StatusUp}}},
		{Name: "infra", Checks: []checks.CheckStatus{
			{Name: "nas-ssh", Status: checks.StatusDown},
			{Name: "nas-tcp", Status: checks.StatusDown},
		}},
	}
	tiles := buildTiles(groups, nil, nil)
	got := tileFor(t, tiles, "pulse")
	if got.Value != "1/3 up" || got.Sub != "nas-ssh down" || got.Class != "down" {
		t.Errorf("checks tile = %+v, want 1/3 up + nas-ssh down", got)
	}
}

func TestBuildTilesPrivateDownCheck(t *testing.T) {
	// A private check's name goes to Secret, which the template blurs, and
	// never into the plain sub line.
	groups := []checks.CheckGroup{{Checks: []checks.CheckStatus{
		{Name: "hidden-nas", Status: checks.StatusDown, Private: true},
	}}}
	tiles := buildTiles(groups, nil, nil)
	got := tileFor(t, tiles, "pulse")
	if got.Secret != "hidden-nas" || got.Sub != "down" || got.Class != "down" {
		t.Errorf("checks tile = %+v, want the name in Secret only", got)
	}

	tmpl, err := template.ParseFS(web.FS, "templates/tiles.html")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "tiles", map[string]any{"Tiles": tiles}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `<span class="secret" data-reveal="hidden-nas"`) {
		t.Errorf("the private name is not blurred:\n%s", out.String())
	}
}

func TestBuildTilesNoChecks(t *testing.T) {
	got := tileFor(t, buildTiles(nil, nil, nil), "pulse")
	if got.Value != "0/0 up" || got.Sub != "no checks configured" {
		t.Errorf("checks tile = %+v, want 0/0 up + no checks configured", got)
	}
}

func TestBuildTilesUnknownCountsAsUp(t *testing.T) {
	// Fresh start: a check with no result yet is unknown, not down (§7's
	// recorded rule: up = total − down).
	groups := []checks.CheckGroup{{Checks: []checks.CheckStatus{
		{Name: "web", Status: checks.StatusUnknown},
		{Name: "nas", Status: checks.StatusDown},
	}}}
	got := tileFor(t, buildTiles(groups, nil, nil), "pulse")
	if got.Value != "1/2 up" || got.Sub != "nas down" {
		t.Errorf("checks tile = %+v, want 1/2 up + nas down", got)
	}
}

func TestBuildTilesDegraded(t *testing.T) {
	// Nil panels and an unreachable router each degrade their tiles to "—"
	// with a hint; nothing fails.
	tiles := buildTiles(nil, nil, nil)
	for _, icon := range []string{"bolt", "globe", "wifi"} {
		got := tileFor(t, tiles, icon)
		if got.Value != "—" || got.Sub == "" {
			t.Errorf("tile %s = %+v, want — with a hint", icon, got)
		}
	}

	unreachable := &mikrotik.Panel{Unreachable: true, ErrText: "connect: refused"}
	for _, icon := range []string{"globe", "wifi"} {
		got := tileFor(t, buildTiles(nil, nil, unreachable), icon)
		if got.Value != "—" || got.Sub != "router unreachable" {
			t.Errorf("tile %s = %+v, want — router unreachable", icon, got)
		}
	}

	noData := &electricity.Panel{}
	got := tileFor(t, buildTiles(nil, noData, nil), "bolt")
	if got.Value != "—" || got.Sub != "no prices yet" {
		t.Errorf("price tile = %+v, want — no prices yet", got)
	}

	waiting := &mikrotik.Panel{} // reachable, nothing polled yet
	if got := tileFor(t, buildTiles(nil, nil, waiting), "globe"); got.Sub != "waiting for the first poll" {
		t.Errorf("wan tile = %+v, want the waiting hint", got)
	}
	if got := tileFor(t, buildTiles(nil, nil, waiting), "wifi"); got.Sub != "waiting for the first poll" {
		t.Errorf("wifi tile = %+v, want the waiting hint", got)
	}

	// A poll has landed (health data present) but the rate needs a second
	// poll: the wifi list is already known, the wan tile still waits.
	polled := &mikrotik.Panel{
		Health: mikrotik.Health{HasData: true, Model: "hEX"},
		WiFi:   mikrotik.WiFi{Count: 3},
	}
	if got := tileFor(t, buildTiles(nil, nil, polled), "globe"); got.Sub != "waiting for the first rate" {
		t.Errorf("wan tile = %+v, want the rate hint", got)
	}
	if got := tileFor(t, buildTiles(nil, nil, polled), "wifi"); got.Value != "3 clients" {
		t.Errorf("wifi tile = %+v, want the known count", got)
	}
}
