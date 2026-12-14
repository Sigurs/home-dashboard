package fixtures

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// get fetches a path from the fixture handler, with Basic auth.
func get(t *testing.T, path string) *http.Response {
	t.Helper()
	srv := httptest.NewServer(Handler())
	t.Cleanup(srv.Close)
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(DummyUser, DummyPassword)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestRestEndpointsRequireAuthHeader(t *testing.T) {
	srv := httptest.NewServer(Handler())
	t.Cleanup(srv.Close)
	// No Authorization header → 401, like the real router.
	resp, err := srv.Client().Get(srv.URL + "/rest/system/resource")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no-auth status = %d, want 401", resp.StatusCode)
	}
	// The price endpoint needs no auth, like the real API.
	resp2, err := srv.Client().Get(srv.URL + "/TodayAndDayForward")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("price status = %d, want 200", resp2.StatusCode)
	}
}

func TestCountersRiseBetweenReads(t *testing.T) {
	// One handler, two reads with elapsed time between them: the byte
	// counters must be higher in the second (PLAN.md §10).
	srv := httptest.NewServer(Handler())
	t.Cleanup(srv.Close)
	read := func() (rx, tx int64) {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/rest/interface?name=ether1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(DummyUser, DummyPassword)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var rows []struct {
			RxByte string `json:"rx-byte"`
			TxByte string `json:"tx-byte"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 {
			t.Fatalf("got %d interface rows, want 1", len(rows))
		}
		var ok bool
		rx, ok = parseInt(t, rows[0].RxByte)
		if !ok {
			t.Fatalf("rx-byte %q is not a number", rows[0].RxByte)
		}
		tx, _ = parseInt(t, rows[0].TxByte)
		return rx, tx
	}
	rx1, tx1 := read()
	time.Sleep(50 * time.Millisecond)
	rx2, tx2 := read()
	if rx2 <= rx1 || tx2 <= tx1 {
		t.Errorf("counters did not rise: rx %d→%d, tx %d→%d", rx1, rx2, tx1, tx2)
	}
}

func parseInt(t *testing.T, s string) (int64, bool) {
	t.Helper()
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int64(r-'0')
	}
	return n, true
}

func TestResourceShapeMatchesFieldReference(t *testing.T) {
	resp := get(t, "/rest/system/resource")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var r map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	// Every value a string, memory as raw byte counts (the field reference).
	if _, err := parseInt(t, r["free-memory"]); !err {
		t.Errorf("free-memory %q is not a raw byte count", r["free-memory"])
	}
	if _, err := parseInt(t, r["total-memory"]); !err {
		t.Errorf("total-memory %q is not a raw byte count", r["total-memory"])
	}
	if r["board-name"] == "" || r["version"] == "" || r["uptime"] == "" {
		t.Errorf("resource has empty fields: %+v", r)
	}
}

func TestHealthTemperatureNameIsNotHardcoded(t *testing.T) {
	resp := get(t, "/rest/system/health")
	var entries []map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range entries {
		if e["name"] == "board-temperature1" && e["value"] != "" {
			found = true
		}
		if e["name"] == "temperature" {
			t.Error("fixture uses the generic name; the point is a device-specific one")
		}
	}
	if !found {
		t.Error("no board-temperature1 entry in health fixture")
	}
}

func TestPricesShape(t *testing.T) {
	resp := get(t, "/TodayAndDayForward")
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) < 96 {
		t.Fatalf("got %d slots, want at least one day", len(items))
	}
	// The first slot starts at local midnight today: parsing it must give
	// a time whose hour/minute are zero, and the slots must be 15 minutes
	// apart and ordered.
	first, err := time.Parse(time.RFC3339, items[0]["DateTime"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if first.Hour() != 0 || first.Minute() != 0 {
		t.Errorf("first slot %v is not local midnight", first)
	}
	second, err := time.Parse(time.RFC3339, items[1]["DateTime"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if !second.After(first) || second.Sub(first) != 15*time.Minute {
		t.Errorf("slots not 15 min apart: %v → %v", first, second)
	}
	// Prices are EUR/kWh no-VAT in a sane range.
	p, ok := items[0]["PriceNoTax"].(float64)
	if !ok || p <= 0 || p >= 1 {
		t.Errorf("PriceNoTax = %v, want a positive EUR/kWh value", items[0]["PriceNoTax"])
	}
}
