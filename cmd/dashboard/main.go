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

	"github.com/sigurs/home-dashboard/internal/web"
)

func main() {
	listen := flag.String("listen", ":8080", "address to serve on")
	flag.Parse()

	srv := &http.Server{
		Addr:    *listen,
		Handler: web.NewMux(),
	}

	// signal.NotifyContext cancels ctx on SIGTERM or SIGINT. The server
	// blocks in ListenAndServe, so the shutdown runs in a goroutine that
	// waits for that cancellation — the standard Go graceful-shutdown
	// pattern (Python would just call server.shutdown() from a signal
	// handler thread).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown", "err", err)
		}
	}()

	slog.Info("listening", "addr", *listen)
	// ListenAndServe always returns an error; ErrServerClosed is the
	// expected one after a graceful Shutdown, so ignore only that.
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}
