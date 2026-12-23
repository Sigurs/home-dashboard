package icons

import (
	"compress/gzip"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	png = "\x89PNG\r\n\x1a\n rest"
	svg = `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`
)

// site starts an icon site on loopback.
func site(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func servePNG(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, png) }

// testFetcher is the real fetcher, except that it reaches 127.0.0.1, where
// the test sites listen. All other blocked addresses stay blocked.
func testFetcher() *fetcher {
	f := newFetcher()
	f.blocked = func(a netip.Addr) bool {
		return a != netip.MustParseAddr("127.0.0.1") && blockedAddr(a)
	}
	return f
}

func wantErr(t *testing.T, f *fetcher, source, want string) {
	t.Helper()
	contentType, data, err := f.fetch(context.Background(), source)
	if err == nil || err.Error() != want || contentType != "" || data != nil {
		t.Errorf("fetch %s = %q, %d bytes, err %v; want %q", source, contentType, len(data), err, want)
	}
}

func TestFetchTypes(t *testing.T) {
	var body string
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png") // whatever it is
		fmt.Fprint(w, body)
	})
	f := testFetcher()
	for want, content := range map[string]string{
		"image/png":    png,
		"image/jpeg":   "\xff\xd8\xff rest",
		"image/gif":    "GIF89a rest",
		"image/webp":   "RIFF\x04\x00\x00\x00WEBPVP8 rest",
		"image/bmp":    "BM rest",
		"image/x-icon": "\x00\x00\x01\x00 rest",
	} {
		body = content
		got, data, err := f.fetch(context.Background(), srv.URL)
		if err != nil || got != want || string(data) != content {
			t.Errorf("%s: got %q %q, err %v", want, got, data, err)
		}
	}
	for _, body = range []string{"", "<!DOCTYPE html><title>Login</title>", svg, `<?xml version="1.0"?>` + svg, "%PDF-1.7"} {
		wantErr(t, f, srv.URL, "not a supported image")
	}
}

func TestFetchLimits(t *testing.T) {
	stop := make(chan struct{})
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/max":
			fmt.Fprint(w, png+strings.Repeat("x", maxIconSize-len(png)))
		case "/large":
			fmt.Fprint(w, png+strings.Repeat("x", maxIconSize-len(png)+1))
		case "/bomb":
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			fmt.Fprint(gz, png+strings.Repeat("x", 4*maxIconSize))
			gz.Close()
		case "/hang":
			<-stop
		case "/slow-body":
			fmt.Fprint(w, png)
			w.(http.Flusher).Flush()
			<-stop
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, png)
		}
	})
	defer close(stop)
	f := testFetcher()
	if _, data, err := f.fetch(context.Background(), srv.URL+"/max"); err != nil || len(data) != maxIconSize {
		t.Errorf("256 KB: %d bytes, err %v; want it accepted", len(data), err)
	}
	wantErr(t, f, srv.URL+"/large", "too large")
	wantErr(t, f, srv.URL+"/bomb", "too large")
	wantErr(t, f, srv.URL+"/none", "status 404")

	if f.client.Timeout != 5*time.Second {
		t.Errorf("timeout = %v, want 5s", f.client.Timeout)
	}
	f.client.Timeout = 100 * time.Millisecond
	wantErr(t, f, srv.URL+"/hang", "timeout")
	wantErr(t, f, srv.URL+"/slow-body", "timeout")
}

func TestFetchRedirects(t *testing.T) {
	var final http.Header
	var target string
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		var left int
		switch {
		case r.URL.Path == "/to":
			// Written by hand: http.Redirect would clean the address.
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusFound)
		case r.URL.Path == "/0":
			final = r.Header.Clone()
			fmt.Fprint(w, png)
		default:
			fmt.Sscanf(r.URL.Path, "/%d", &left)
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "1"})
			http.Redirect(w, r, fmt.Sprintf("/%d", left-1), http.StatusFound)
		}
	})
	f := testFetcher()
	if _, _, err := f.fetch(context.Background(), srv.URL+"/3?token=secret"); err != nil {
		t.Errorf("three redirects: %v", err)
	}
	for _, name := range []string{"Referer", "Cookie", "Authorization"} {
		if v := final.Get(name); v != "" {
			t.Errorf("the redirect target received %s: %q", name, v)
		}
	}
	wantErr(t, f, srv.URL+"/4", "too many redirects")

	// The rules for addresses apply to every redirect.
	host := strings.TrimPrefix(srv.URL, "http://")
	_, port, _ := net.SplitHostPort(host)
	for to, want := range map[string]string{
		"ftp://" + host + "/0":                 "address not allowed",
		"file:///etc/passwd":                   "address not allowed",
		"http://user:pass@" + host + "/0":      "address not allowed",
		"http://169.254.169.254/":              "blocked address",
		"http://[::ffff:169.254.169.254]/":     "blocked address",
		"http://[::ffff:a9fe:a9fe]/":           "blocked address",
		"http://[::1]:" + port + "/0":          "blocked address",
		"http://127.0.0.2:" + port + "/0":      "blocked address",
		"http://0.0.0.0:" + port + "/0":        "blocked address",
		"http://[::ffff:7f00:2]:" + port + "/": "blocked address",
	} {
		target = to
		wantErr(t, f, srv.URL+"/to", want)
	}
}

// With the real address check, a site on loopback is never contacted, also
// not under a name or behind a redirect.
func TestFetchNeverReachesLoopback(t *testing.T) {
	var hits atomic.Int32
	srv := site(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		servePNG(w, r)
	})
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	f := newFetcher()
	for _, host := range []string{"127.0.0.1", "localhost", "[::ffff:127.0.0.1]", "0.0.0.0"} {
		wantErr(t, f, "http://"+host+":"+port+"/", "blocked address")
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the loopback site got %d requests, want 0", n)
	}
}

// With the real address check, a site in a private range works. The test
// container has such an address itself.
func TestFetchPrivateAddress(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		ip := a.(*net.IPNet).IP
		if ip.To4() == nil || !ip.IsPrivate() {
			continue
		}
		listener, err := net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewUnstartedServer(http.HandlerFunc(servePNG))
		srv.Listener.Close()
		srv.Listener = listener
		srv.Start()
		defer srv.Close()
		if _, _, err := newFetcher().fetch(context.Background(), srv.URL); err != nil {
			t.Errorf("fetch from %s: %v", ip, err)
		}
		return
	}
	t.Skip("no private address in this environment")
}

func TestBlockedAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "127.8.8.8": true, "0.0.0.0": true, "169.254.169.254": true,
		"224.0.0.1": true, "239.1.2.3": true,
		"::1": true, "::": true, "fe80::1": true, "fe80::1%eth0": true, "ff02::1": true,
		"::ffff:127.0.0.1": true, "::ffff:169.254.169.254": true, "::ffff:0.0.0.0": true, "::ffff:224.0.0.1": true,

		"192.168.1.1": false, "10.0.0.1": false, "172.16.0.1": false, "93.184.215.14": false,
		"fd00::1": false, "2001:db8::1": false, "::ffff:192.168.1.1": false,
	} {
		if got := blockedAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("blockedAddr(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestFetchRejectsAddresses(t *testing.T) {
	srv := site(t, servePNG)
	host := strings.TrimPrefix(srv.URL, "http://")
	f := testFetcher()
	for _, source := range []string{
		"", "/icon.png", "ftp://" + host + "/", "file:///etc/passwd", "gopher://" + host, "javascript:alert(1)",
		"data:image/png;base64,iVBORw0KGgo=", "http://", "http://user@" + host, "http://user:pass@" + host,
		"http://%zz/", "http://a b/",
	} {
		wantErr(t, f, source, "address not allowed")
	}
}

func TestFetchVerifiesCertificates(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(servePNG))
	srv.StartTLS()
	defer srv.Close()
	wantErr(t, testFetcher(), srv.URL, "certificate")
}

func TestReasonsHideTheAddress(t *testing.T) {
	srv := site(t, servePNG)
	gone := srv.URL
	srv.Close()
	wantErr(t, testFetcher(), gone+"/icon.png?token=secret", "connection failed")

	dns := &url.Error{Op: "Get", URL: "https://a/icon.png?token=secret", Err: &net.DNSError{Err: "no such host", Name: "a"}}
	if got := reason(dns); got != "name not resolved" {
		t.Errorf("reason = %q", got)
	}
}
