// Package web holds the HTTP server: routes, middleware and static serving.
// The index page lives in internal/links now (it needs database data).
package web

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/sigurs/home-dashboard/web"
)

// Pinger is the slice of *pgxpool.Pool the health handler needs. A one-method
// interface so the handler tests can fake a healthy or unhealthy database
// without a server; *pgxpool.Pool satisfies it directly.
type Pinger interface {
	Ping(ctx context.Context) error
}

// SecurityHeaders sets the §6 cross-cutting security headers on every
// response. The CSP allows images from anywhere (favicons of arbitrary link
// targets) plus data: URIs, but scripts, styles and everything else only
// from this origin — which is why SortableJS is vendored under /static/
// instead of loaded from a CDN.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src * data:; style-src 'self'; script-src 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		// Not no-referrer: with that, browsers send Origin: null with form
		// posts, which the cross-origin protection rejects.
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// NewMux builds the dashboard's router: health, static files and (registered
// by internal/links) the page and its routes.
//
// Go 1.22+ http.ServeMux patterns encode the method in the pattern string,
// e.g. "GET /healthz" only matches GET requests.
func NewMux(pinger Pinger) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		// The request context is cancelled when the client goes away, which
		// is exactly when a ping should stop.
		if err := pinger.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// fs.Sub narrows the embedded FS to static/, so URLs map to files.
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic("embed FS is broken: " + err.Error())
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	return mux
}
