package checks

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sigurs/home-dashboard/internal/config"
)

// Unit tests run without a database; the tests that need one (uptime,
// scheduler) skip unless DATABASE_URL is set, i.e. when run via
// ./build.sh test.

func check(name, typ, target string) config.Check {
	return config.Check{Name: name, Type: typ, Target: target, Interval: "30s", Timeout: "5s"}
}

func TestCheckHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/teapot":
			w.WriteHeader(http.StatusTeapot)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/boom":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	r := run(ctx, check("ok", "http", srv.URL), 5*time.Second)
	if !r.ok {
		t.Errorf("200 response: ok = false, detail %q", r.detail)
	}
	if r.latency <= 0 {
		t.Errorf("latency = %v, want > 0", r.latency)
	}
	if r.certExpiry != nil {
		t.Error("plain HTTP should not record a certificate expiry")
	}

	r = run(ctx, check("err", "http", srv.URL+"/missing"), 5*time.Second)
	if r.ok {
		t.Error("404 response: ok = true, want false")
	}
	if r.detail == "" {
		t.Error("down check should carry the error detail")
	}

	// A 500 is down too (§6: healthy is 200–399 or expect_status).
	r = run(ctx, check("boom", "http", srv.URL+"/boom"), 5*time.Second)
	if r.ok {
		t.Error("500 response: ok = true, want false")
	}

	// expect_status (§6): healthy means 200–399 OR the configured status.
	c := check("teapot", "http", srv.URL+"/teapot")
	if r := run(ctx, c, 5*time.Second); r.ok {
		t.Error("418 without expect_status: ok = true, want false")
	}
	c.ExpectStatus = http.StatusTeapot
	if r := run(ctx, c, 5*time.Second); !r.ok {
		t.Error("418 with expect_status 418: ok = false")
	}
}

func TestCheckHTTPSlow(t *testing.T) {
	// A handler slower than the threshold: the latency is recorded and the
	// classification turns yellow (§6).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1050 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	r := run(context.Background(), check("slow", "http", srv.URL), 5*time.Second)
	if !r.ok {
		t.Fatalf("slow handler: ok = false, detail %q", r.detail)
	}
	if r.latency <= SlowThreshold {
		t.Fatalf("latency = %v, want > %v", r.latency, SlowThreshold)
	}
	if got := classify(r.ok, r.latency, r.certExpiry, time.Now(), SlowThreshold); got != StatusWarn {
		t.Errorf("classify = %q, want %q", got, StatusWarn)
	}
}

func TestCheckHTTPNoRedirect(t *testing.T) {
	// §6: redirects to other hosts are not followed. The checker returns
	// the 3xx as-is (healthy: 3xx is inside 200–399) and the other server
	// is never contacted.
	var otherHits int
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer target.Close()

	r := run(context.Background(), check("redirect", "http", target.URL), 5*time.Second)
	if !r.ok {
		t.Errorf("302 response: ok = false, detail %q", r.detail)
	}
	if otherHits != 0 {
		t.Errorf("redirect target was contacted %d times, want 0", otherHits)
	}
}

func TestCheckHTTPSCert(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx := context.Background()
	// The self-signed certificate fails verification without skip (§6).
	if r := run(ctx, check("tls", "http", srv.URL), 5*time.Second); r.ok {
		t.Error("self-signed cert without tls_skip_verify: ok = true, want false")
	}

	c := check("tls", "http", srv.URL)
	c.TLSSkipVerify = true
	r := run(ctx, c, 5*time.Second)
	if !r.ok {
		t.Fatalf("self-signed cert with tls_skip_verify: ok = false, detail %q", r.detail)
	}
	// The certificate expiry is captured from the TLS connection state.
	if r.certExpiry == nil {
		t.Fatal("certificate expiry not recorded")
	}
	if !r.certExpiry.Equal(srv.Certificate().NotAfter) {
		t.Errorf("cert expiry %v, want the server certificate's %v",
			r.certExpiry.Format(time.RFC3339), srv.Certificate().NotAfter.Format(time.RFC3339))
	}
}

func TestClassify(t *testing.T) {
	// Pure-function tests with synthetic dates: offsets computed at
	// runtime, no literal timestamps (§0).
	now := time.Date(2030, 6, 15, 12, 0, 0, 0, time.UTC)
	cert := func(d time.Duration) *time.Time {
		t := now.Add(d)
		return &t
	}

	tests := []struct {
		name string
		ok   bool
		lat  time.Duration
		cert *time.Time
		want Status
		slow time.Duration
	}{
		{"up", true, 10 * time.Millisecond, nil, StatusUp, SlowThreshold},
		{"down wins over everything", false, time.Hour, cert(time.Hour), StatusDown, SlowThreshold},
		{"cert expires in 13 days", true, time.Millisecond, cert(13 * 24 * time.Hour), StatusWarn, SlowThreshold},
		{"cert expires in exactly 14 days", true, time.Millisecond, cert(14 * 24 * time.Hour), StatusUp, SlowThreshold},
		{"cert expires in 15 days", true, time.Millisecond, cert(15 * 24 * time.Hour), StatusUp, SlowThreshold},
		{"latency over the threshold", true, SlowThreshold + time.Millisecond, nil, StatusWarn, SlowThreshold},
		{"latency at the threshold", true, SlowThreshold, nil, StatusUp, SlowThreshold},
		{"small custom threshold", true, 50 * time.Millisecond, nil, StatusWarn, 40 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classify(tt.ok, tt.lat, tt.cert, now, tt.slow); got != tt.want {
				t.Errorf("classify = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckHTTPTimeout(t *testing.T) {
	// A target that accepts but never answers within the check's timeout
	// ends the run as down (spec: "a hung target times out").
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	start := time.Now()
	r := run(context.Background(), check("hang", "http", srv.URL), 100*time.Millisecond)
	elapsed := time.Since(start)
	if r.ok {
		t.Errorf("hung target: ok = true, want false")
	}
	if !strings.Contains(r.detail, "deadline") && !strings.Contains(r.detail, "timeout") {
		t.Errorf("detail = %q, want it to name the timeout", r.detail)
	}
	if elapsed > time.Second {
		t.Errorf("run took %v, want it bounded by the ~100 ms timeout", elapsed)
	}
}

func TestCheckSSHTimeout(t *testing.T) {
	// A listener that accepts but stays silent hits the read deadline and
	// ends the run as down.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var silent []net.Conn // keep the accepted conns open until the test ends
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			// Keep the connection open without ever writing a banner;
			// the checker's read deadline is what ends the run.
			silent = append(silent, conn)
		}
	}()

	r := run(context.Background(), check("ssh", "ssh", ln.Addr().String()), 100*time.Millisecond)
	if r.ok {
		t.Error("silent SSH listener: ok = true, want false")
	}
}

func TestCheckTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := ln.Addr().String()
	// Accept and forget so the dial completes without blocking.
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	r := run(context.Background(), check("tcp", "tcp", target), 5*time.Second)
	if !r.ok {
		t.Errorf("open port: ok = false, detail %q", r.detail)
	}
	ln.Close()

	// A closed port: dial fails (§6 red dot).
	r = run(context.Background(), check("tcp", "tcp", target), 5*time.Second)
	if r.ok {
		t.Error("closed port: ok = true, want false")
	}
}

func TestCheckSSH(t *testing.T) {
	bannerServer := func(line string, closeImmediately bool) string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				if !closeImmediately {
					fmt.Fprint(conn, line)
				}
				conn.Close()
			}
		}()
		t.Cleanup(func() { ln.Close() })
		return ln.Addr().String()
	}

	r := run(context.Background(), check("ssh", "ssh", bannerServer("SSH-2.0-test\r\n", false)), 5*time.Second)
	if !r.ok {
		t.Errorf("SSH banner: ok = false, detail %q", r.detail)
	}

	r = run(context.Background(), check("ssh", "ssh", bannerServer("garbage\r\n", false)), 5*time.Second)
	if r.ok {
		t.Error("garbage banner: ok = true, want false")
	}
	if !strings.Contains(r.detail, "no SSH banner") {
		t.Errorf("detail = %q, want it to name the missing banner", r.detail)
	}

	// A listener that closes without sending anything is down too.
	r = run(context.Background(), check("ssh", "ssh", bannerServer("", true)), 5*time.Second)
	if r.ok {
		t.Error("closed connection: ok = true, want false")
	}
}
