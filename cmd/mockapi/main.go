// Command mockapi is the local test double (PLAN.md §2/§10): it serves the
// embedded MikroTik REST fixtures and the fake spot-hinta price API from
// internal/mikrotik/fixtures — the same package the dashboard's tests serve
// from httptest, so there is one source of truth. It never touches a real
// router or the real price API.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/sigurs/home-dashboard/internal/mikrotik/fixtures"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	addr := flag.String("addr", ":8081", "listen address")
	flag.Parse()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           fixtures.Handler(),
		ReadHeaderTimeout: 5e9, // 5 s
	}
	slog.Info("mockapi listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}
