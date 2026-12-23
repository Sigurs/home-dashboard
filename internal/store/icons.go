// Link icon queries (openspec change cached-link-icons): copies of the icons
// that internal/icons fetches, keyed by the address they came from.
package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LinkIcon says which image is stored for an address, without the image.
type LinkIcon struct {
	Hash      string
	FetchedAt time.Time
}

// ListLinkIcons returns the stored icons by source address.
func ListLinkIcons(ctx context.Context, pool *pgxpool.Pool) (map[string]LinkIcon, error) {
	rows, err := pool.Query(ctx, `SELECT source_url, hash, fetched_at FROM link_icons`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]LinkIcon{}
	for rows.Next() {
		var source string
		var icon LinkIcon
		if err := rows.Scan(&source, &icon.Hash, &icon.FetchedAt); err != nil {
			return nil, err
		}
		out[source] = icon
	}
	return out, rows.Err()
}

// SaveLinkIcon stores the image fetched from source just now, replacing an
// older one.
func SaveLinkIcon(ctx context.Context, pool *pgxpool.Pool, source, contentType string, data []byte) error {
	sum := sha256.Sum256(data)
	_, err := pool.Exec(ctx, `
		INSERT INTO link_icons (source_url, hash, content_type, data, fetched_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (source_url) DO UPDATE SET hash = EXCLUDED.hash,
			content_type = EXCLUDED.content_type, data = EXCLUDED.data, fetched_at = EXCLUDED.fetched_at`,
		source, hex.EncodeToString(sum[:]), contentType, data)
	return err
}

// GetLinkIcon returns the image with the given hash; ok is false when there
// is none.
func GetLinkIcon(ctx context.Context, pool *pgxpool.Pool, hash string) (contentType string, data []byte, ok bool, err error) {
	// Several addresses can hold the same image; any of the rows will do.
	err = pool.QueryRow(ctx, `SELECT content_type, data FROM link_icons WHERE hash = $1 LIMIT 1`,
		hash).Scan(&contentType, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false, nil
	}
	return contentType, data, err == nil, err
}

// DeleteOtherLinkIcons removes the icons whose address is not in sources and
// returns how many there were.
func DeleteOtherLinkIcons(ctx context.Context, pool *pgxpool.Pool, sources []string) (int64, error) {
	// A nil slice becomes NULL, and comparing with NULL would delete nothing.
	tag, err := pool.Exec(ctx,
		`DELETE FROM link_icons WHERE source_url <> ALL(COALESCE($1::text[], '{}'))`, sources)
	return tag.RowsAffected(), err
}
