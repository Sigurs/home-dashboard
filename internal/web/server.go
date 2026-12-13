// Package web holds the HTTP server: routes, templates and render helpers.
package web

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"text/template"

	"github.com/sigurs/home-dashboard/web"
)

// Pinger is the slice of *pgxpool.Pool the health handler needs. A one-method
// interface so the handler tests can fake a healthy or unhealthy database
// without a server; *pgxpool.Pool satisfies it directly.
type Pinger interface {
	Ping(ctx context.Context) error
}

// indexTmpl is parsed once at startup; template.Must panics on a broken
// template, which is what we want for a template that is part of the code.
var indexTmpl = template.Must(template.ParseFS(web.FS, "templates/index.html"))

// indexHTML is rendered once: the page is static in this phase, so there is
// no reason to run the template again per request.
var indexHTML = func() []byte {
	var buf bytes.Buffer
	if err := indexTmpl.Execute(&buf, nil); err != nil {
		panic("index template: " + err.Error())
	}
	return buf.Bytes()
}()

// NewMux builds the dashboard's router.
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

	// "GET /{$}" matches exactly "/", not every path.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})

	// fs.Sub narrows the embedded FS to static/, so URLs map to files.
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic("embed FS is broken: " + err.Error())
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	return mux
}
