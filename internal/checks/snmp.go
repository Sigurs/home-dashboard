// Host metrics over SNMPv3 (openspec change snmp-host-metrics): CPU, memory
// and disk utilization for the checks that have SNMP switched on.
package checks

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/sigurs/home-dashboard/internal/config"
)

// The objects read, from HOST-RESOURCES-MIB (hr…) and UCD-SNMP-MIB (mem…).
const (
	oidProcessorLoad = ".1.3.6.1.2.1.25.3.3.1.2" // one row per processor
	oidStorageEntry  = ".1.3.6.1.2.1.25.2.3.1"   // .column.index

	oidMemTotal    = ".1.3.6.1.4.1.2021.4.5.0"
	oidMemFree     = ".1.3.6.1.4.1.2021.4.6.0" // named memAvailReal, but it is free memory
	oidMemBuffer   = ".1.3.6.1.4.1.2021.4.14.0"
	oidMemCached   = ".1.3.6.1.4.1.2021.4.15.0"
	oidMemSysAvail = ".1.3.6.1.4.1.2021.4.27.0" // the kernel's MemAvailable, net-snmp 5.9.1+

	storageRAM       = ".1.3.6.1.2.1.25.2.1.2"
	storageFixedDisk = ".1.3.6.1.2.1.25.2.1.4"
)

const errNoCredentials = "SNMP credentials are not configured"

// maxWalkRows stops an agent that keeps inventing rows.
const maxWalkRows = 10000

// metrics is the outcome of one SNMP read. nil means "not reported"; err is
// set when the read failed.
type metrics struct {
	cpu, mem, disk *int // percent
	diskName       string
	diskDetail     string
	err            string
}

// logAttrs are the metrics' fields of the check's log line.
func (m metrics) logAttrs(host string) []any {
	attrs := []any{"snmp_host", host, "snmp_ok", m.err == ""}
	if m.err != "" {
		return append(attrs, "snmp_err", m.err)
	}
	for _, v := range []struct {
		key string
		pct *int
	}{{"cpu_pct", m.cpu}, {"mem_pct", m.mem}, {"disk_pct", m.disk}} {
		if v.pct != nil {
			attrs = append(attrs, v.key, *v.pct)
		}
	}
	if m.diskName != "" {
		attrs = append(attrs, "disk", m.diskName)
	}
	return attrs
}

// readMetrics reads one host, bounded by timeout. Without credentials it
// sends nothing.
func readMetrics(ctx context.Context, creds config.SNMP, host string, timeout time.Duration) metrics {
	if !creds.Configured() {
		return metrics{err: errNoCredentials}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return safely(func() metrics {
		pdus, err := fetch(ctx, creds, host, timeout)
		if err != nil {
			return metrics{err: cleanText(err.Error())}
		}
		return compute(pdus)
	})
}

// safely turns a panic into a failed read. In Go a panic in any goroutine
// ends the whole program (unlike an exception in a Python thread), and the
// SNMP library has had bugs where a malformed packet caused one.
func safely(read func() metrics) (m metrics) {
	defer func() {
		if p := recover(); p != nil {
			m = metrics{err: cleanText(fmt.Sprintf("unreadable SNMP answer: %v", p))}
		}
	}()
	return read()
}

// fetch opens a new SNMPv3 session and returns every value read. The session
// always authenticates and encrypts; there is no fallback.
func fetch(ctx context.Context, creds config.SNMP, host string, timeout time.Duration) ([]gosnmp.SnmpPDU, error) {
	target, port, err := config.SplitSNMPHost(host)
	if err != nil {
		return nil, err
	}
	auth := gosnmp.SHA256
	if creds.AuthProtocol == "sha" {
		auth = gosnmp.SHA
	}
	g := &gosnmp.GoSNMP{
		Context:        ctx,
		Transport:      "udp",
		Target:         target,
		Port:           port,
		Version:        gosnmp.Version3,
		Timeout:        timeout / 2, // per attempt: one retry fits in the limit
		Retries:        1,
		MaxOids:        gosnmp.MaxOids,
		MaxRepetitions: 25,
		SecurityModel:  gosnmp.UserSecurityModel,
		MsgFlags:       gosnmp.AuthPriv,
		SecurityParameters: &gosnmp.UsmSecurityParameters{
			UserName:                 creds.Username,
			AuthenticationProtocol:   auth,
			AuthenticationPassphrase: creds.AuthPassphrase,
			PrivacyProtocol:          gosnmp.AES,
			PrivacyPassphrase:        creds.PrivPassphrase,
		},
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	defer g.Conn.Close()

	// Hosts without the UCD memory objects answer "no such object" per
	// value, which compute skips.
	got, err := g.Get([]string{oidMemTotal, oidMemFree, oidMemBuffer, oidMemCached, oidMemSysAvail})
	if err != nil {
		return nil, err
	}
	pdus := got.Variables
	for _, root := range []string{oidProcessorLoad, oidStorageEntry} {
		rows := 0
		err := g.BulkWalk(root, func(p gosnmp.SnmpPDU) error {
			if rows++; rows > maxWalkRows {
				return errors.New("the SNMP agent returned too many rows")
			}
			pdus = append(pdus, p)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return pdus, nil
}

// storageEntry is one row of the host's storage table.
type storageEntry struct {
	typ, name        string
	unit, size, used int64
}

// valid rejects empty entries and impossible numbers.
func (e storageEntry) valid() bool {
	return e.size > 0 && e.used >= 0 && e.used <= e.size
}

// compute turns the received values into the three metrics. It is pure, so
// the special cases are table tests.
func compute(pdus []gosnmp.SnmpPDU) metrics {
	var loads []int64
	mem := map[string]int64{}
	storage := map[string]*storageEntry{} // by row index
	for _, p := range pdus {
		if _, ok := strings.CutPrefix(p.Name, oidProcessorLoad+"."); ok {
			if n, ok := number(p); ok && n >= 0 && n <= 100 {
				loads = append(loads, n)
			}
			continue
		}
		rest, ok := strings.CutPrefix(p.Name, oidStorageEntry+".")
		if !ok {
			if n, ok := number(p); ok {
				mem[p.Name] = n
			}
			continue
		}
		column, index, _ := strings.Cut(rest, ".")
		e := storage[index]
		if e == nil {
			e = &storageEntry{}
			storage[index] = e
		}
		switch column {
		case "2":
			e.typ, _ = p.Value.(string)
		case "3":
			b, _ := p.Value.([]byte)
			e.name = cleanText(string(b))
		case "4":
			e.unit, _ = number(p)
		case "5":
			e.size = unsigned32(p)
		case "6":
			e.used = unsigned32(p)
		}
	}

	m := metrics{cpu: cpuPct(loads), mem: memPct(mem, storage)}
	if disks := diskList(storage); len(disks) > 0 {
		m.disk, m.diskName = &disks[0].pct, disks[0].name
		parts := make([]string, len(disks))
		for i, d := range disks {
			parts[i] = d.name + " " + strconv.Itoa(d.pct) + "%"
		}
		m.diskDetail = strings.Join(parts, ", ")
	}
	if m.cpu == nil && m.mem == nil && m.disk == nil {
		m.err = "the SNMP agent returned no CPU, memory or disk values (check what its user may read)"
	}
	return m
}

func cpuPct(loads []int64) *int {
	if len(loads) == 0 {
		return nil
	}
	var sum int64
	for _, l := range loads {
		sum += l
	}
	return percent(sum, int64(len(loads))*100)
}

// memPct prefers the kernel's estimate of available memory, then free +
// buffers + cache, then the generic RAM entry. On Linux that last one counts
// cache as used, so it is only for hosts without the other values.
func memPct(mem map[string]int64, storage map[string]*storageEntry) *int {
	total := mem[oidMemTotal]
	if avail := mem[oidMemSysAvail]; avail > 0 && avail <= total {
		return percent(total-avail, total)
	}
	free, hasFree := mem[oidMemFree]
	cached, hasCached := mem[oidMemCached]
	if avail := free + mem[oidMemBuffer] + cached; hasFree && hasCached && avail > 0 && avail <= total {
		return percent(total-avail, total)
	}
	var ram storageEntry
	for _, e := range storage {
		if e.typ == storageRAM && e.valid() && e.size > ram.size {
			ram = *e
		}
	}
	if ram.size == 0 {
		return nil
	}
	return percent(ram.used, ram.size)
}

type disk struct {
	name string
	pct  int
}

// diskList returns the host's fixed disks, fullest first and the shortest
// path first on a tie. A filesystem mounted at several paths (bind mounts,
// btrfs subvolumes) reports identical numbers and is listed once.
func diskList(storage map[string]*storageEntry) []disk {
	type numbers struct{ unit, size, used int64 }
	names := map[numbers]string{}
	for _, e := range storage {
		if e.typ != storageFixedDisk || !e.valid() || systemMount(e.name) {
			continue
		}
		key := numbers{e.unit, e.size, e.used}
		if old, seen := names[key]; !seen || byPath(e.name, old) < 0 {
			names[key] = e.name
		}
	}
	disks := make([]disk, 0, len(names))
	for n, name := range names {
		disks = append(disks, disk{name, *percent(n.used, n.size)})
	}
	slices.SortFunc(disks, func(a, b disk) int {
		if a.pct != b.pct {
			return b.pct - a.pct
		}
		return byPath(a.name, b.name)
	})
	return disks
}

func byPath(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// systemMount reports the kernel's and runtime's own mounts.
func systemMount(path string) bool {
	for _, dir := range []string{"/dev", "/run", "/proc", "/sys"} {
		if path == dir || strings.HasPrefix(path, dir+"/") {
			return true
		}
	}
	return false
}

func percent(part, whole int64) *int {
	p := int(math.Round(float64(part) * 100 / float64(whole)))
	return &p
}

// number returns an integer value; ok is false for "no such object" and
// other non-numbers.
func number(p gosnmp.SnmpPDU) (n int64, ok bool) {
	switch p.Type {
	case gosnmp.Integer, gosnmp.Gauge32, gosnmp.Counter32, gosnmp.Uinteger32,
		gosnmp.Counter64: // net-snmp sends the memory values as Counter64
		return gosnmp.ToBigInt(p.Value).Int64(), true
	}
	return 0, false
}

// unsigned32 reads a storage count. Some agents send large volumes as a
// negative 32-bit number, which is the unsigned value's bit pattern.
func unsigned32(p gosnmp.SnmpPDU) int64 {
	n, _ := number(p)
	if n < 0 {
		n += 1 << 32
	}
	return n
}

// cleanText makes text from the network storable and short: Postgres rejects
// NUL bytes and invalid UTF-8, which would lose the whole result row.
func cleanText(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}
