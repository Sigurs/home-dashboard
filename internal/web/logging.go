package web

import (
	"log/slog"
	"net/http"
	"time"
)

// LogRequests wraps h with per-request logging (PLAN.md §6 cross-cutting):
// one JSON line with the method, path, response status and handling duration.
func LogRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(rec, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// statusRecorder captures the status code the handler wrote so the
// middleware can log it. A handler that never calls WriteHeader gets 200
// (net/http's default), which is why status starts at 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
