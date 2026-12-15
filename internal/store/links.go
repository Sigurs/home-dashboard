// Link queries: short links and bookmark groups/bookmarks (PLAN.md §6).
// Same pattern as the rest of this package: plain functions over a
// *pgxpool.Pool, no repository struct.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ShortLink is one entry of the top bar.
type ShortLink struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	IconURL  string `json:"icon_url"`
	Position int    `json:"position"`
}

// BookmarkGroup is a named column of bookmarks.
type BookmarkGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// Bookmark is one link inside a group.
type Bookmark struct {
	ID          int64  `json:"id"`
	GroupID     int64  `json:"group_id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	IconURL     string `json:"icon_url"`
	Position    int    `json:"position"`
}

// ErrInvalidEntry marks a validation failure (bad URL scheme or title
// length); handlers turn it into a 4xx instead of a 500.
var ErrInvalidEntry = errors.New("invalid entry")

// ValidateEntry enforces the §6 rules: the URL must parse and be http or
// https (so javascript:, data: and friends are rejected), and the title must
// be 1–100 characters (counted in runes, not bytes).
func ValidateEntry(title, rawURL string) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(title)); n < 1 || n > 100 {
		return fmt.Errorf("%w: title must be 1-100 characters, got %d", ErrInvalidEntry, n)
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: url %q: %v", ErrInvalidEntry, rawURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: url %q: scheme must be http or https, got %q", ErrInvalidEntry, rawURL, u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("%w: url %q: missing host", ErrInvalidEntry, rawURL)
	}
	return nil
}

// ListShortLinks returns all short links in display order.
func ListShortLinks(ctx context.Context, pool *pgxpool.Pool) ([]ShortLink, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, title, url, COALESCE(icon_url, ''), position FROM shortlinks ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShortLink
	for rows.Next() {
		var s ShortLink
		if err := rows.Scan(&s.ID, &s.Title, &s.URL, &s.IconURL, &s.Position); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreateShortLink inserts a link at the end and returns its new row.
func CreateShortLink(ctx context.Context, pool *pgxpool.Pool, title, rawURL, iconURL string) (ShortLink, error) {
	if err := ValidateEntry(title, rawURL); err != nil {
		return ShortLink{}, err
	}
	var s ShortLink
	err := pool.QueryRow(ctx, `
		INSERT INTO shortlinks (title, url, icon_url, position)
		VALUES ($1, $2, NULLIF($3, ''),
		        (SELECT COALESCE(MAX(position), -1) + 1 FROM shortlinks))
		RETURNING id, title, url, COALESCE(icon_url, ''), position`,
		strings.TrimSpace(title), strings.TrimSpace(rawURL), strings.TrimSpace(iconURL),
	).Scan(&s.ID, &s.Title, &s.URL, &s.IconURL, &s.Position)
	return s, err
}

// UpdateShortLink changes title/url/icon of one link.
func UpdateShortLink(ctx context.Context, pool *pgxpool.Pool, id int64, title, rawURL, iconURL string) error {
	if err := ValidateEntry(title, rawURL); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `
		UPDATE shortlinks SET title = $1, url = $2, icon_url = NULLIF($3, '') WHERE id = $4`,
		strings.TrimSpace(title), strings.TrimSpace(rawURL), strings.TrimSpace(iconURL), id)
	return err
}

// DeleteShortLink removes one link.
func DeleteShortLink(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM shortlinks WHERE id = $1`, id)
	return err
}

// ListBookmarkGroups returns all groups in display order.
func ListBookmarkGroups(ctx context.Context, pool *pgxpool.Pool) ([]BookmarkGroup, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, name, position FROM bookmark_groups ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BookmarkGroup
	for rows.Next() {
		var g BookmarkGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Position); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateBookmarkGroup inserts a group at the end and returns its new row.
func CreateBookmarkGroup(ctx context.Context, pool *pgxpool.Pool, name string) (BookmarkGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return BookmarkGroup{}, fmt.Errorf("%w: group name must be 1-100 characters", ErrInvalidEntry)
	}
	var g BookmarkGroup
	err := pool.QueryRow(ctx, `
		INSERT INTO bookmark_groups (name, position)
		VALUES ($1, (SELECT COALESCE(MAX(position), -1) + 1 FROM bookmark_groups))
		RETURNING id, name, position`, name,
	).Scan(&g.ID, &g.Name, &g.Position)
	return g, err
}

// UpdateBookmarkGroup renames one group.
func UpdateBookmarkGroup(ctx context.Context, pool *pgxpool.Pool, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return fmt.Errorf("%w: group name must be 1-100 characters", ErrInvalidEntry)
	}
	_, err := pool.Exec(ctx, `UPDATE bookmark_groups SET name = $1 WHERE id = $2`, name, id)
	return err
}

// DeleteBookmarkGroup removes one group; its bookmarks go with it
// (ON DELETE CASCADE in the schema).
func DeleteBookmarkGroup(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM bookmark_groups WHERE id = $1`, id)
	return err
}

// ListBookmarks returns all bookmarks in display order.
func ListBookmarks(ctx context.Context, pool *pgxpool.Pool) ([]Bookmark, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, group_id, title, url, COALESCE(description, ''), COALESCE(icon_url, ''), position
		FROM bookmarks ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bookmark
	for rows.Next() {
		var b Bookmark
		if err := rows.Scan(&b.ID, &b.GroupID, &b.Title, &b.URL, &b.Description, &b.IconURL, &b.Position); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CreateBookmark inserts a bookmark at the end of its group and returns the
// new row.
func CreateBookmark(ctx context.Context, pool *pgxpool.Pool, groupID int64, title, rawURL, description, iconURL string) (Bookmark, error) {
	if err := ValidateEntry(title, rawURL); err != nil {
		return Bookmark{}, err
	}
	var b Bookmark
	err := pool.QueryRow(ctx, `
		INSERT INTO bookmarks (group_id, title, url, description, icon_url, position)
		SELECT $1, $2, $3, NULLIF($4, ''), NULLIF($5, ''),
		       COALESCE(MAX(position), -1) + 1 FROM bookmarks WHERE group_id = $1
		RETURNING id, group_id, title, url, COALESCE(description, ''), COALESCE(icon_url, ''), position`,
		groupID, strings.TrimSpace(title), strings.TrimSpace(rawURL),
		strings.TrimSpace(description), strings.TrimSpace(iconURL),
	).Scan(&b.ID, &b.GroupID, &b.Title, &b.URL, &b.Description, &b.IconURL, &b.Position)
	return b, err
}

// UpdateBookmark changes title/url/description/icon of one bookmark.
func UpdateBookmark(ctx context.Context, pool *pgxpool.Pool, id int64, title, rawURL, description, iconURL string) error {
	if err := ValidateEntry(title, rawURL); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `
		UPDATE bookmarks SET title = $1, url = $2, description = NULLIF($3, ''), icon_url = NULLIF($4, '')
		WHERE id = $5`,
		strings.TrimSpace(title), strings.TrimSpace(rawURL),
		strings.TrimSpace(description), strings.TrimSpace(iconURL), id)
	return err
}

// DeleteBookmark removes one bookmark.
func DeleteBookmark(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM bookmarks WHERE id = $1`, id)
	return err
}

// ReorderShortLinks rewrites position from the given id order, in one
// transaction: either the whole order lands or nothing changes.
func ReorderShortLinks(ctx context.Context, pool *pgxpool.Pool, ids []int64) error {
	return reorder(ctx, pool, "shortlinks", ids, 0)
}

// ReorderGroups rewrites position from the given id order, in one
// transaction.
func ReorderGroups(ctx context.Context, pool *pgxpool.Pool, ids []int64) error {
	return reorder(ctx, pool, "bookmark_groups", ids, 0)
}

// ReorderBookmarks rewrites position from the given id order in one
// transaction. When groupID is nonzero, the bookmarks are moved into that
// group first — that is how drag-and-drop moves a bookmark between groups.
func ReorderBookmarks(ctx context.Context, pool *pgxpool.Pool, ids []int64, groupID int64) error {
	return reorder(ctx, pool, "bookmarks", ids, groupID)
}

// reorder is the shared transaction: every id must exist (else rollback),
// then position = index in the id list. table is one of three fixed names
// chosen by the callers above, never user input.
func reorder(ctx context.Context, pool *pgxpool.Pool, table string, ids []int64, groupID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	if groupID != 0 {
		if _, err := tx.Exec(ctx,
			`SELECT 1 FROM bookmark_groups WHERE id = $1`, groupID); err != nil {
			return fmt.Errorf("reorder %s: target group: %w", table, err)
		}
	}
	for i, id := range ids {
		if groupID != 0 {
			if _, err := tx.Exec(ctx,
				`UPDATE `+table+` SET position = $1, group_id = $2 WHERE id = $3`, i, groupID, id); err != nil {
				return fmt.Errorf("reorder %s: %w", table, err)
			}
		} else {
			if _, err := tx.Exec(ctx,
				`UPDATE `+table+` SET position = $1 WHERE id = $2`, i, id); err != nil {
				return fmt.Errorf("reorder %s: %w", table, err)
			}
		}
	}
	// An id that does not exist updates nothing; detect that and roll back
	// so a bad request cannot half-apply.
	var n int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM `+table+` WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
		return fmt.Errorf("reorder %s: %w", table, err)
	}
	if n != len(ids) {
		// A stale id set is the caller's fault, so it is a validation error
		// (4xx), not a server error.
		return fmt.Errorf("%w: reorder %s: unknown id(s)", ErrInvalidEntry, table)
	}
	return tx.Commit(ctx)
}

// ExportData is the §6 export/import shape: no ids and no positions, those
// are assigned on import. Todos is a pointer so import can tell an absent
// `todos` key (nil — a pre-todos export: stored todos stay untouched) from
// an empty array (clears them); export always sets it.
type ExportData struct {
	ShortLinks []ExportShortLink `json:"shortlinks"`
	Groups     []ExportGroup     `json:"groups"`
	Todos      *[]ExportTodo     `json:"todos"`
}

// ExportShortLink is one exported short link.
type ExportShortLink struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	IconURL string `json:"icon_url,omitempty"`
}

// ExportGroup is one exported group with its bookmarks.
type ExportGroup struct {
	Name      string           `json:"name"`
	Bookmarks []ExportBookmark `json:"bookmarks,omitempty"`
}

// ExportBookmark is one exported bookmark.
type ExportBookmark struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	IconURL     string `json:"icon_url,omitempty"`
}

// ExportTodo is one exported todo. The due date is a YYYY-MM-DD string
// (empty = no due date), so the JSON stays round-trip stable.
type ExportTodo struct {
	Title    string `json:"title"`
	DueDate  string `json:"due_date,omitempty"`
	Priority string `json:"priority"`
	Done     bool   `json:"done"`
}

// Export returns everything as the §6 JSON shape.
func Export(ctx context.Context, pool *pgxpool.Pool) (ExportData, error) {
	var data ExportData
	links, err := ListShortLinks(ctx, pool)
	if err != nil {
		return data, err
	}
	for _, s := range links {
		data.ShortLinks = append(data.ShortLinks, ExportShortLink{s.Title, s.URL, s.IconURL})
	}
	groups, err := ListBookmarkGroups(ctx, pool)
	if err != nil {
		return data, err
	}
	bookmarks, err := ListBookmarks(ctx, pool)
	if err != nil {
		return data, err
	}
	for _, g := range groups {
		eg := ExportGroup{Name: g.Name}
		for _, b := range bookmarks {
			if b.GroupID == g.ID {
				eg.Bookmarks = append(eg.Bookmarks, ExportBookmark{b.Title, b.URL, b.Description, b.IconURL})
			}
		}
		data.Groups = append(data.Groups, eg)
	}
	// Todos always appear in the export (empty list included), so a round
	// trip is byte-stable and an import of a current export restores them.
	todos := []ExportTodo{}
	tds, err := ListTodos(ctx, pool)
	if err != nil {
		return data, err
	}
	for _, td := range tds {
		et := ExportTodo{Title: td.Title, Priority: td.Priority, Done: td.Done}
		if td.DueDate != nil {
			et.DueDate = td.DueDate.Format("2006-01-02")
		}
		todos = append(todos, et)
	}
	data.Todos = &todos
	return data, nil
}

// Import replaces ALL short links, groups and bookmarks with data, in one
// transaction. Every entry is validated first, so an invalid import leaves
// the old data untouched.
func Import(ctx context.Context, pool *pgxpool.Pool, data ExportData) error {
	for _, s := range data.ShortLinks {
		if err := ValidateEntry(s.Title, s.URL); err != nil {
			return err
		}
	}
	for _, g := range data.Groups {
		if strings.TrimSpace(g.Name) == "" || utf8.RuneCountInString(g.Name) > 100 {
			return fmt.Errorf("%w: group name must be 1-100 characters", ErrInvalidEntry)
		}
		for _, b := range g.Bookmarks {
			if err := ValidateEntry(b.Title, b.URL); err != nil {
				return err
			}
		}
	}
	// Todos are validated only when the key is present: an import without
	// it leaves the stored todos untouched (owner: a stale pre-todos
	// export must not wipe them).
	if data.Todos != nil {
		for _, td := range *data.Todos {
			if err := validateTodo(td.Title, td.Priority, td.DueDate); err != nil {
				return err
			}
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	if _, err := tx.Exec(ctx,
		`DELETE FROM bookmarks; DELETE FROM bookmark_groups; DELETE FROM shortlinks`); err != nil {
		return err
	}
	for i, s := range data.ShortLinks {
		if _, err := tx.Exec(ctx, `
			INSERT INTO shortlinks (title, url, icon_url, position) VALUES ($1, $2, NULLIF($3, ''), $4)`,
			strings.TrimSpace(s.Title), strings.TrimSpace(s.URL), strings.TrimSpace(s.IconURL), i); err != nil {
			return err
		}
	}
	for i, g := range data.Groups {
		var groupID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO bookmark_groups (name, position) VALUES ($1, $2) RETURNING id`,
			strings.TrimSpace(g.Name), i).Scan(&groupID); err != nil {
			return err
		}
		for j, b := range g.Bookmarks {
			if _, err := tx.Exec(ctx, `
				INSERT INTO bookmarks (group_id, title, url, description, icon_url, position)
				VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6)`,
				groupID, strings.TrimSpace(b.Title), strings.TrimSpace(b.URL),
				strings.TrimSpace(b.Description), strings.TrimSpace(b.IconURL), j); err != nil {
				return err
			}
		}
	}
	// Only when the import carried a todos key: replace the stored todos
	// in the same transaction (an empty array clears them).
	if data.Todos != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM todos`); err != nil {
			return err
		}
		for i, td := range *data.Todos {
			due, err := parseDueDate(strings.TrimSpace(td.DueDate))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO todos (title, due_date, priority, done, position)
				VALUES ($1, $2, $3, $4, $5)`,
				strings.TrimSpace(td.Title), due, strings.TrimSpace(td.Priority), td.Done, i); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// seedExamples is what SeedIfEmpty inserts when the tables are empty. The
// URLs are placeholders on purpose (example.com and public docs sites): the
// real LAN hostnames are unknown, and the seed rows exist so the page is not
// blank on first run. Chosen per PLAN.md §6; recorded in NOTES.md.
var seedExamples = ExportData{
	ShortLinks: []ExportShortLink{
		{Title: "ArgoCD", URL: "https://argo.example.com"},
		{Title: "Notes", URL: "https://notes.example.com"},
		{Title: "Chat", URL: "https://chat.example.com"},
	},
	Groups: []ExportGroup{
		{Name: "Examples", Bookmarks: []ExportBookmark{
			{Title: "Go", URL: "https://go.dev"},
			{Title: "PostgreSQL", URL: "https://www.postgresql.org"},
			{Title: "MDN", URL: "https://developer.mozilla.org"},
		}},
	},
}

// SeedIfEmpty inserts the example data when — and only when — all three link
// tables are empty, so first run shows something and an existing setup is
// never touched.
func SeedIfEmpty(ctx context.Context, pool *pgxpool.Pool) error {
	var n int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM shortlinks)
		     + (SELECT count(*) FROM bookmark_groups)
		     + (SELECT count(*) FROM bookmarks)`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return Import(ctx, pool, seedExamples)
}

// DecodeExport parses an import request body. Kept here so the handler stays
// thin and the json tag rules live with the type.
func DecodeExport(body []byte) (ExportData, error) {
	var data ExportData
	if err := json.Unmarshal(body, &data); err != nil {
		return ExportData{}, fmt.Errorf("%w: malformed JSON: %v", ErrInvalidEntry, err)
	}
	return data, nil
}
