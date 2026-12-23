package icons

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// The limits of one fetch (openspec change cached-link-icons, design
// Decision 3).
const (
	fetchTimeout = 5 * time.Second // with redirects and body
	maxRedirects = 3
	maxIconSize  = 256 << 10 // after decompression
)

// fetchError is a failure as one of a few fixed texts. Go's own HTTP errors
// contain the address, which can hold a secret, so they are never logged.
type fetchError string

func (e fetchError) Error() string { return string(e) }

const (
	errAddress   = fetchError("address not allowed")
	errBlocked   = fetchError("blocked address")
	errRedirects = fetchError("too many redirects")
	errTooLarge  = fetchError("too large")
	errType      = fetchError("not a supported image")
)

type fetcher struct {
	client *http.Client
	// blocked decides about the address of every connection. Tests replace
	// it, because their servers listen on loopback.
	blocked func(netip.Addr) bool
}

func newFetcher() *fetcher {
	f := &fetcher{blocked: blockedAddr}
	dialer := &net.Dialer{
		// Control runs after name resolution and before connecting, so it
		// also covers redirects and names whose address changes.
		Control: func(_, address string, _ syscall.RawConn) error {
			target, err := netip.ParseAddrPort(address)
			if err != nil || f.blocked(target.Addr()) {
				return errBlocked
			}
			return nil
		},
	}
	f.client = &http.Client{
		Timeout: fetchTimeout,
		// An own transport without a proxy: the address check would only see
		// the proxy. One request per site and day needs no keep-alive.
		Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errRedirects
			}
			// Go adds the previous address here, which can hold a secret.
			req.Header.Del("Referer")
			return checkURL(req.URL)
		},
	}
	return f
}

// blockedAddr reports the addresses that no icon is fetched from: this
// container itself and link-local ones, such as the cloud metadata service.
// Private ranges are allowed, because most links point there.
func blockedAddr(a netip.Addr) bool {
	a = a.Unmap() // ::ffff:127.0.0.1 is 127.0.0.1
	return a.IsLoopback() || a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsMulticast()
}

func checkURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return errAddress
	}
	return nil
}

// fetch downloads one icon. Every error is a fetchError.
func (f *fetcher) fetch(ctx context.Context, source string) (contentType string, data []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil || checkURL(req.URL) != nil {
		return "", nil, errAddress
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return "", nil, reason(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fetchError(fmt.Sprintf("status %d", resp.StatusCode))
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxIconSize+1))
	if err != nil {
		return "", nil, reason(err)
	}
	if len(data) > maxIconSize {
		return "", nil, errTooLarge
	}
	// The content decides, not the site's header. SVG is not recognised, on
	// purpose: it can contain scripts, which would run with our rights.
	contentType = http.DetectContentType(data)
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/x-icon":
		return contentType, data, nil
	}
	return "", nil, errType
}

// reason turns an error of net/http into a text without the address.
// errors.As is like isinstance, applied to every wrapped error.
func reason(err error) fetchError {
	var fixed fetchError
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &fixed):
		return fixed
	case errors.As(err, &cert):
		return "certificate"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.As(err, &dns):
		return "name not resolved"
	}
	return "connection failed"
}
