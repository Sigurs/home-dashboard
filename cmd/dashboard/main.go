// Command dashboard serves the home dashboard web page.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sigurs/home-dashboard/internal/about"
	"github.com/sigurs/home-dashboard/internal/checks"
	"github.com/sigurs/home-dashboard/internal/config"
	"github.com/sigurs/home-dashboard/internal/electricity"
	"github.com/sigurs/home-dashboard/internal/github"
	"github.com/sigurs/home-dashboard/internal/icons"
	"github.com/sigurs/home-dashboard/internal/links"
	"github.com/sigurs/home-dashboard/internal/mikrotik"
	"github.com/sigurs/home-dashboard/internal/store"
	"github.com/sigurs/home-dashboard/internal/todos"
	"github.com/sigurs/home-dashboard/internal/web"
)

func main() {
	// JSON logs from the first line on (PLAN.md §6).
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	configPath := flag.String("config", "/config.yaml", "path to the config file")
	flag.Parse()

	// flag.Parse stops at the first non-flag argument, so
	// `dashboard healthcheck` leaves flag.Arg(0) == "healthcheck".
	if flag.Arg(0) == "healthcheck" {
		os.Exit(healthcheck(*configPath))
	}
	run(*configPath)
}

// healthcheck is the compose healthcheck command: the distroless runtime
// image has no curl, so the binary checks its own database connection and
// exits 0 (healthy) or 1.
func healthcheck(configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		slog.Error("healthcheck", "err", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("healthcheck", "err", err)
		return 1
	}
	pool.Close()
	return 0
}

func run(configPath string) {
	cfg, err := config.Load(configPath)
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}

	// signal.NotifyContext cancels ctx on SIGTERM or SIGINT. The server
	// blocks in ListenAndServe, so the shutdown runs in a goroutine that
	// waits for that cancellation — the standard Go graceful-shutdown
	// pattern (Python would just call server.shutdown() from a signal
	// handler thread).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := store.Migrate(ctx, pool); err != nil {
		slog.Error("migrations", "err", err)
		os.Exit(1)
	}

	// First run: fill the link tables with examples so the page is not
	// blank (§6). A no-op once the tables have any rows.
	if err := store.SeedIfEmpty(ctx, pool); err != nil {
		slog.Error("seeding", "err", err)
		os.Exit(1)
	}

	// The retention job shares the shutdown context: cancelling ctx on
	// SIGTERM stops it (PLAN.md §5).
	store.StartRetention(ctx, pool)

	// The config file's checks seed the checks table once (insert-only, by
	// name); the database is the source of truth afterwards, so restarts
	// never undo UI edits and a check removed from the config stays stored.
	if err := store.SeedChecks(ctx, pool, cfg.Checks); err != nil {
		slog.Error("seeding checks", "err", err)
		os.Exit(1)
	}

	// The reload channel carries the CRUD handlers' "checks changed" signal
	// to the scheduler's reconciler (buffered, capacity 1: bursts coalesce,
	// and the reconciler's safety ticker converges even a lost signal).
	reload := make(chan struct{}, 1)

	// The check reconciler shares the same context: cancelling ctx on
	// SIGTERM stops it and every check goroutine (§6).
	checks.Start(ctx, pool, reload, cfg.SNMP)

	// The price fetcher shares the same context: cancelling ctx on SIGTERM
	// stops it between fetch cycles (§6).
	electricity.Start(ctx, pool, cfg)

	// The router poller shares the same context (§6): cancelling ctx stops
	// it between poll cycles.
	poller := mikrotik.Start(ctx, pool, cfg)

	// The pull request poller shares the same context.
	prs := github.Start(ctx, cfg.GitHub)

	// The icon fetcher shares the same context. The channel carries the
	// "link stored" signal to it, like reload above.
	refreshIcons := make(chan struct{}, 1)
	icons.Start(ctx, pool, refreshIcons)

	mux := web.NewMux(pool)
	links.Register(mux, pool, cfg, poller, prs, refreshIcons)
	icons.Register(mux, pool)
	todos.Register(mux, pool)
	checks.Register(mux, pool, reload)
	// The about page needs neither the database nor the config (§9).
	about.Register(mux)

	srv := &http.Server{
		Addr:    cfg.Listen,
		Handler: web.LogRequests(web.SecurityHeaders(mux)),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown", "err", err)
		}
	}()

	slog.Info("listening", "addr", cfg.Listen)
	// ListenAndServe always returns an error; ErrServerClosed is the
	// expected one after a graceful Shutdown, so ignore only that.
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}
