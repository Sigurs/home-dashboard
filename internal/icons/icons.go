// Package icons keeps copies of the link icons (openspec change
// cached-link-icons): it fetches them in the background, stores them in the
// database and serves them from the dashboard's own address.
package icons

import (
	"context"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sigurs/home-dashboard/internal/store"
)

const (
	cycleInterval = time.Hour      // also the time until a failed fetch is retried
	maxAge        = 24 * time.Hour // older icons are fetched again
)

// FaviconURL implements the §6 icon rule: the stored icon, or the site's
// favicon.ico when icon_url is empty.
func FaviconURL(iconURL, linkURL string) string {
	if iconURL != "" {
		return iconURL
	}
	u, err := url.Parse(linkURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/favicon.ico"
}

// Register adds the route that serves the stored icons. It only takes the
// hash of a stored icon, never an address to fetch.
func Register(mux *http.ServeMux, pool *pgxpool.Pool) {
	mux.HandleFunc("GET /icons/{hash}", func(w http.ResponseWriter, r *http.Request) {
		hash := r.PathValue("hash")
		if sum, err := hex.DecodeString(hash); err != nil || len(sum) != 32 {
			http.NotFound(w, r)
			return
		}
		contentType, data, ok, err := store.GetLinkIcon(r.Context(), pool, hash)
		if err != nil {
			slog.Error("link icon", "err", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		// The URL changes with the content, so browsers can keep it for good.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Write(data)
	})
}

// Start runs a cycle now, once per hour and on every signal on refresh, until
// ctx, the server's shutdown context, is cancelled.
func Start(ctx context.Context, pool *pgxpool.Pool, refresh <-chan struct{}) {
	go loop(ctx, pool, newFetcher(), refresh)
}

func loop(ctx context.Context, pool *pgxpool.Pool, f *fetcher, refresh <-chan struct{}) {
	ticker := time.NewTicker(cycleInterval)
	defer ticker.Stop()
	for {
		runCycle(ctx, pool, f)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-refresh:
		}
	}
}

// failure is one icon in the log line. It names the host only: the rest of
// the address can hold a secret.
type failure struct {
	Host   string `json:"host"`
	Reason string `json:"reason"`
}

// result is what one cycle did.
type result struct {
	links, addresses, fetched int
	removed                   int64
	failures                  []failure
}

// runCycle runs one cycle and logs exactly one line about it, unless the
// server is shutting down.
func runCycle(ctx context.Context, pool *pgxpool.Pool, f *fetcher) {
	start := time.Now()
	res, err := refreshIcons(ctx, pool, f)
	if ctx.Err() != nil {
		return
	}
	attrs := []any{
		"links", res.links, "addresses", res.addresses, "fetched", res.fetched,
		"failed", len(res.failures), "removed", res.removed, "failures", res.failures,
		"duration_ms", time.Since(start).Milliseconds(),
	}
	if err != nil {
		slog.Error("icon refresh", append(attrs, "err", err)...)
		return
	}
	// A site without an icon is normal, so failures stay at info.
	slog.Info("icon refresh", attrs...)
}

// refreshIcons compares the stored icons with the links, removes those that
// no link uses and fetches the missing and old ones. The returned error is
// one of the database.
func refreshIcons(ctx context.Context, pool *pgxpool.Pool, f *fetcher) (res result, err error) {
	links, err := store.ListShortLinks(ctx, pool)
	if err != nil {
		return res, err
	}
	bookmarks, err := store.ListBookmarks(ctx, pool)
	if err != nil {
		return res, err
	}
	var sources []string
	seen := map[string]bool{"": true} // "": the link has no usable address
	add := func(iconURL, linkURL string) {
		if source := FaviconURL(iconURL, linkURL); !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
	}
	for _, l := range links {
		add(l.IconURL, l.URL)
	}
	for _, b := range bookmarks {
		add(b.IconURL, b.URL)
	}
	res.links, res.addresses = len(links)+len(bookmarks), len(sources)

	if res.removed, err = store.DeleteOtherLinkIcons(ctx, pool, sources); err != nil {
		return res, err
	}
	stored, err := store.ListLinkIcons(ctx, pool)
	if err != nil {
		return res, err
	}
	for _, source := range sources {
		if icon, ok := stored[source]; ok && time.Since(icon.FetchedAt) < maxAge {
			continue
		}
		contentType, data, fetchErr := f.fetch(ctx, source)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if fetchErr != nil {
			res.failures = append(res.failures, failure{hostOf(source), fetchErr.Error()})
			continue
		}
		if saveErr := store.SaveLinkIcon(ctx, pool, source, contentType, data); saveErr != nil {
			// Go on: one icon that cannot be stored must not stop the others.
			res.failures = append(res.failures, failure{hostOf(source), "not stored"})
			err = saveErr
			continue
		}
		res.fetched++
	}
	return res, err
}

func hostOf(source string) string {
	u, err := url.Parse(source)
	if err != nil {
		return ""
	}
	return u.Host
}
