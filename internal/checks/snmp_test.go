package checks

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/store"
)

// The dummy credentials of testdata/snmpd.conf.
var testCreds = config.SNMP{Username: "dashboard", AuthProtocol: "sha256",
	AuthPassphrase: "dummy-auth-pass", PrivPassphrase: "dummy-priv-pass"}

func integer(oid string, n int) gosnmp.SnmpPDU {
	return gosnmp.SnmpPDU{Name: oid, Type: gosnmp.Integer, Value: n}
}

// row builds one storage-table row.
func row(index int, typ, name string, unit, size, used int) []gosnmp.SnmpPDU {
	col := func(c int) string { return fmt.Sprintf("%s.%d.%d", oidStorageEntry, c, index) }
	return []gosnmp.SnmpPDU{
		{Name: col(2), Type: gosnmp.ObjectIdentifier, Value: typ},
		{Name: col(3), Type: gosnmp.OctetString, Value: []byte(name)},
		integer(col(4), unit), integer(col(5), size), integer(col(6), used),
	}
}

func disks(rows ...[]gosnmp.SnmpPDU) []gosnmp.SnmpPDU {
	var out []gosnmp.SnmpPDU
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}

func show(p *int) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprint(*p)
}

func TestCompute(t *testing.T) {
	cpu := func(loads ...int) (out []gosnmp.SnmpPDU) {
		for i, l := range loads {
			out = append(out, integer(fmt.Sprintf("%s.%d", oidProcessorLoad, 196608+i), l))
		}
		return out
	}
	const fd = storageFixedDisk
	missing := gosnmp.SnmpPDU{Name: oidMemSysAvail, Type: gosnmp.NoSuchObject}
	tests := []struct {
		name           string
		in             []gosnmp.SnmpPDU
		cpu, mem, disk string
		detail         string
	}{
		{"cpu mean", cpu(10, 20, 30, 40), "25", "—", "—", ""},
		{"memory: available reported", []gosnmp.SnmpPDU{integer(oidMemTotal, 1000),
			{Name: oidMemSysAvail, Type: gosnmp.Counter64, Value: uint64(600)}, integer(oidMemFree, 100), integer(oidMemCached, 100)}, "—", "40", "—", ""},
		{"memory: older agent", []gosnmp.SnmpPDU{integer(oidMemTotal, 1000), integer(oidMemFree, 100),
			integer(oidMemBuffer, 50), integer(oidMemCached, 350), missing}, "—", "50", "—", ""},
		{"memory: generic entry", row(1, storageRAM, "main memory", 1024, 1000, 700), "—", "70", "—", ""},
		{"memory: generic entry not used when better values exist",
			append(row(1, storageRAM, "Physical memory", 1024, 1000, 990),
				integer(oidMemTotal, 1000), integer(oidMemSysAvail, 600)), "—", "40", "—", ""},
		{"fullest disk", disks(row(31, fd, "/", 4096, 100, 43), row(32, fd, "/data", 4096, 100, 81)),
			"—", "—", "81", "/data 81%, / 43%"},
		{"tie: shorter path", disks(row(31, fd, "/data", 4096, 1000, 500), row(32, fd, "/", 4096, 100, 50)),
			"—", "—", "50", "/ 50%, /data 50%"},
		{"bind mounts and subvolumes listed once",
			disks(row(31, fd, "/home", 4096, 1000, 500), row(32, fd, "/", 4096, 1000, 500), row(33, fd, "/var/log", 4096, 1000, 500)),
			"—", "—", "50", "/ 50%"},
		{"system mounts, other types and empty entries left out",
			disks(row(31, fd, "/", 4096, 100, 10), row(32, fd, "/run/lock", 4096, 100, 90), row(33, fd, "/dev/shm", 4096, 100, 90),
				row(34, ".1.3.6.1.2.1.25.2.1.10", "/mnt/nfs", 4096, 100, 90), row(35, ".1.3.6.1.2.1.25.2.1.3", "Swap space", 1024, 100, 90),
				row(36, fd, "/mnt/hidden", 4096, 0, 0), row(37, fd, "/running", 4096, 100, 5)),
			"—", "—", "10", "/ 10%, /running 5%"},
		{"size above the signed range", row(31, fd, "/big", 4096, -2147483648, 1073741824),
			"—", "—", "50", "/big 50%"},
		{"used above size", disks(row(31, fd, "/bad", 4096, 100, 101), row(32, fd, "/", 4096, 100, 10)),
			"—", "—", "10", "/ 10%"},
		{"RouterOS", append(disks(row(65536, storageRAM, "main memory", 1024, 262144, 63104),
			row(131072, fd, "system disk", 1024, 16384, 11196),
			row(262145, ".1.3.6.1.2.1.25.2.1.3", "disk: tmpfs", 1024, 1000, 0)), cpu(5, 5, 7, 7)...),
			"6", "24", "68", "system disk 68%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := compute(tt.in)
			if m.err != "" {
				t.Fatalf("err = %q", m.err)
			}
			if show(m.cpu) != tt.cpu || show(m.mem) != tt.mem || show(m.disk) != tt.disk || m.diskDetail != tt.detail {
				t.Errorf("got cpu %s mem %s disk %s %q, want %s %s %s %q",
					show(m.cpu), show(m.mem), show(m.disk), m.diskDetail, tt.cpu, tt.mem, tt.disk, tt.detail)
			}
		})
	}

	if m := compute([]gosnmp.SnmpPDU{missing}); !strings.Contains(m.err, "no CPU, memory or disk") {
		t.Errorf("nothing reported: err = %q", m.err)
	}
	// Bytes Postgres would refuse must not reach the result row.
	if m := compute(row(31, fd, "/a\x00b\xff", 4096, 100, 10)); m.diskName != "/ab?" {
		t.Errorf("disk name = %q, want it cleaned", m.diskName)
	}
}

func TestSafelyTurnsPanicIntoError(t *testing.T) {
	m := safely(func() metrics { panic("index out of range") })
	if !strings.Contains(m.err, "index out of range") {
		t.Errorf("err = %q", m.err)
	}
}

// silentAgent is a UDP socket that counts packets and never answers.
func silentAgent(t *testing.T) (addr string, packets func() int) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	got := make(chan struct{}, 1000)
	go func() {
		buf := make([]byte, 2048)
		for {
			if _, _, err := conn.ReadFrom(buf); err != nil {
				return
			}
			got <- struct{}{}
		}
	}()
	return conn.LocalAddr().String(), func() int { return len(got) }
}

func TestReadMetricsLimits(t *testing.T) {
	addr, packets := silentAgent(t)

	if m := readMetrics(context.Background(), config.SNMP{AuthProtocol: "sha256"}, addr, time.Second); m.err != errNoCredentials {
		t.Errorf("without credentials: err = %q", m.err)
	}
	time.Sleep(100 * time.Millisecond)
	if n := packets(); n != 0 {
		t.Errorf("without credentials: %d packets sent, want 0", n)
	}

	start := time.Now()
	m := readMetrics(context.Background(), testCreds, addr, 500*time.Millisecond)
	if m.err == "" {
		t.Error("a silent agent gave no error")
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Errorf("silent agent took %v with a 500ms limit", d)
	}
	if packets() == 0 {
		t.Error("no packet sent with credentials")
	}
}

// TestReadMetricsRealAgent talks SNMPv3 to the compose stack's snmpd.
func TestReadMetricsRealAgent(t *testing.T) {
	host := os.Getenv("SNMP_TEST_HOST")
	if host == "" {
		t.Skip("SNMP_TEST_HOST not set; runs via ./build.sh test")
	}
	ctx := context.Background()
	// The agent reports CPU load only once it has collected some history.
	var m metrics
	for i := 0; i < 90; i++ {
		if m = readMetrics(ctx, testCreds, host, 5*time.Second); m.err == "" && m.cpu != nil {
			break
		}
		time.Sleep(time.Second)
	}
	if m.err != "" || m.cpu == nil || m.mem == nil {
		t.Fatalf("metrics = cpu %s mem %s err %q, want CPU and memory", show(m.cpu), show(m.mem), m.err)
	}
	if *m.mem < 1 || *m.mem > 100 {
		t.Errorf("mem = %d%%", *m.mem)
	}

	// The memory value must come from the kernel's estimate, not from a
	// fallback that would also give a plausible number.
	pdus, err := fetch(ctx, testCreds, host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	mem := map[string]int64{}
	for _, p := range pdus {
		if n, ok := number(p); ok {
			mem[p.Name] = n
		}
	}
	if mem[oidMemSysAvail] <= 0 || mem[oidMemTotal] < mem[oidMemSysAvail] {
		t.Errorf("total %d, available %d: want both read", mem[oidMemTotal], mem[oidMemSysAvail])
	}

	for name, change := range map[string]func(*config.SNMP){
		"auth passphrase": func(c *config.SNMP) { c.AuthPassphrase = "wrong-auth-pass" },
		"priv passphrase": func(c *config.SNMP) { c.PrivPassphrase = "wrong-priv-pass" },
		"username":        func(c *config.SNMP) { c.Username = "nobody" },
		"protocol":        func(c *config.SNMP) { c.AuthProtocol = "sha" },
	} {
		bad := testCreds
		change(&bad)
		m := readMetrics(ctx, bad, host, 2*time.Second)
		t.Logf("wrong %s: %s", name, m.err)
		if m.err == "" {
			t.Errorf("wrong %s: read succeeded", name)
		}
		if strings.Contains(m.err, "-pass") {
			t.Errorf("wrong %s: error %q contains a passphrase", name, m.err)
		}
	}
}

// --- scheduler, panel and form ------------------------------------------------

func latestResult(t *testing.T, name string) store.CheckResult {
	t.Helper()
	latest, err := store.LatestCheckResults(context.Background(), testPool)
	if err != nil {
		t.Fatal(err)
	}
	return latest[name]
}

// tcpTarget returns an address that accepts connections.
func tcpTarget(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().String()
}

// SNMP off: credentials and a stored host alone never cause a packet.
func TestSNMPOffSendsNothing(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	addr, packets := silentAgent(t)
	runAndStore(context.Background(), testPool, testCreds,
		store.Check{Name: "off", Type: "tcp", Target: tcpTarget(t), SNMPHost: addr}, 200*time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	if n := packets(); n != 0 {
		t.Errorf("%d packets sent while SNMP is off", n)
	}
	if r := latestResult(t, "off"); !r.OK || r.MetricsError != "" || r.CPUPct != nil {
		t.Errorf("result = %+v, want up without metrics", r)
	}
}

func TestSNMPFailureKeepsStatus(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	addr, _ := silentAgent(t)
	c := store.Check{Name: "nas", Type: "tcp", Target: tcpTarget(t), SNMPEnabled: true, SNMPHost: addr}
	runAndStore(context.Background(), testPool, testCreds, c, 200*time.Millisecond)
	if r := latestResult(t, "nas"); !r.OK || r.LatencyMS >= 200 || r.MetricsError == "" {
		t.Errorf("result = %+v, want up with its own latency and a metrics error", r)
	}
	if n := countResults(t, "nas"); n != 1 {
		t.Errorf("%d rows for one run, want 1", n)
	}
	runAndStore(context.Background(), testPool, config.SNMP{}, c, 200*time.Millisecond)
	if r := latestResult(t, "nas"); !r.OK || r.MetricsError != errNoCredentials {
		t.Errorf("result = %+v, want the missing credentials named", r)
	}
}

func TestMetricsStoredWhenCheckFails(t *testing.T) {
	requireDB(t)
	host := os.Getenv("SNMP_TEST_HOST")
	if host == "" {
		t.Skip("SNMP_TEST_HOST not set; runs via ./build.sh test")
	}
	resetChecks(t)
	runAndStore(context.Background(), testPool, testCreds,
		store.Check{Name: "down", Type: "tcp", Target: "127.0.0.1:1", SNMPEnabled: true, SNMPHost: host}, 5*time.Second)
	if r := latestResult(t, "down"); r.OK || r.MemPct == nil {
		t.Errorf("result = %+v, want down with metrics", r)
	}
}

func TestSNMPEditRestartsCheck(t *testing.T) {
	a := store.Check{Name: "a", SNMPEnabled: true, SNMPHost: "x"}
	off, moved := a, a
	off.SNMPEnabled = false
	moved.SNMPHost = "y"
	if !sameDef(a, a) || sameDef(a, off) || sameDef(a, moved) {
		t.Error("sameDef must compare the SNMP switch and host")
	}
}

func TestMetricsLine(t *testing.T) {
	n := func(v int) *int { return &v }
	full := store.CheckResult{OK: true, CPUPct: n(12), MemPct: n(43), DiskPct: n(81), DiskName: "/data", DiskDetail: "/data 81%, / 43%"}
	line := func(enabled bool, r store.CheckResult) CheckStatus {
		groups := panelFrom([]store.Check{{Name: "a", SNMPEnabled: enabled, SNMPHost: "x"}},
			map[string]store.CheckResult{"a": r}, nil, nil)
		return groups[0].Checks[0]
	}
	for _, tt := range []struct {
		name         string
		enabled      bool
		r            store.CheckResult
		metrics      []Metric
		text, detail string
	}{
		{"values", true, full, []Metric{{"CPU", n(12)}, {"RAM", n(43)}, {"Disk /data", n(81)}}, "", "/data 81%, / 43%"},
		{"missing metric", true, store.CheckResult{MemPct: n(43)}, []Metric{{"CPU", nil}, {"RAM", n(43)}, {"Disk", nil}}, "", ""},
		{"failed", true, store.CheckResult{MetricsError: "request timeout"}, nil, "Metrics unavailable", "request timeout"},
		{"no credentials", true, store.CheckResult{MetricsError: errNoCredentials}, nil,
			"Metrics unavailable: SNMP credentials are not configured", errNoCredentials},
		{"switched on, not read yet", true, store.CheckResult{OK: true}, nil, "", ""},
		{"off with older metrics", false, full, nil, "", ""},
		{"off with an older failure", false, store.CheckResult{MetricsError: "request timeout"}, nil, "", ""},
	} {
		st := line(tt.enabled, tt.r)
		if st.MetricsText != tt.text || st.MetricsDetail != tt.detail {
			t.Errorf("%s: %q / %q, want %q / %q", tt.name, st.MetricsText, st.MetricsDetail, tt.text, tt.detail)
		}
		// DeepEqual compares the percentages behind the pointers.
		if !reflect.DeepEqual(st.Metrics, tt.metrics) {
			t.Errorf("%s: metrics %v, want %v", tt.name, st.Metrics, tt.metrics)
		}
	}
}

func TestSNMPForm(t *testing.T) {
	requireDB(t)
	resetChecks(t)
	stored := func() store.Check {
		t.Helper()
		checks, err := store.ListChecks(context.Background(), testPool)
		if err != nil || len(checks) != 1 {
			t.Fatalf("checks = %+v, err %v", checks, err)
		}
		return checks[0]
	}
	form := func(extra ...string) url.Values {
		v := url.Values{"name": {"nas"}, "type": {"tcp"}, "target": {"nas.lan:22"}}
		for i := 0; i < len(extra); i += 2 {
			v.Set(extra[i], extra[i+1])
		}
		return v
	}
	postForm(t, "/checks", form())
	if c := stored(); c.SNMPEnabled || c.SNMPHost != "" {
		t.Errorf("default = %+v, want SNMP off", c)
	}
	path := fmt.Sprintf("/checks/%d", stored().ID)

	// On, off (an unticked checkbox is absent from the post) and on again.
	postForm(t, path, form("snmp_enabled", "on", "snmp_host", "nas.lan"))
	if c := stored(); !c.SNMPEnabled || c.SNMPHost != "nas.lan" {
		t.Errorf("on = %+v", c)
	}
	postForm(t, path, form("snmp_host", "nas.lan"))
	if c := stored(); c.SNMPEnabled || c.SNMPHost != "nas.lan" {
		t.Errorf("off = %+v, want the host kept", c)
	}
	postForm(t, path, form("snmp_enabled", "on", "snmp_host", stored().SNMPHost))
	if c := stored(); !c.SNMPEnabled || c.SNMPHost != "nas.lan" {
		t.Errorf("on again = %+v", c)
	}

	for _, bad := range []url.Values{
		form("snmp_enabled", "on"),
		form("snmp_enabled", "on", "snmp_host", "http://evil.lan/"),
	} {
		if loc := postForm(t, path, bad).Header().Get("Location"); !strings.Contains(loc, "error=") {
			t.Errorf("%v: Location %q, want an error", bad, loc)
		}
	}
	if c := stored(); !c.SNMPEnabled || c.SNMPHost != "nas.lan" {
		t.Errorf("a rejected edit changed the check: %+v", c)
	}
}
