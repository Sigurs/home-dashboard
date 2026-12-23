package store

import (
	"encoding/json"
	"testing"
)

// TestMigrateIconsOnExistingDatabase: the upgrade path from a version 5
// database that already holds links.
func TestMigrateIconsOnExistingDatabase(t *testing.T) {
	ctx, pool := newCheckDB(t)
	for _, sql := range []string{
		`DROP TABLE link_icons`,
		`DELETE FROM schema_migrations WHERE version >= 6`,
		`INSERT INTO shortlinks (title, url, position) VALUES ('NAS', 'https://nas.lan', 0)`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if v := migrationVersion(t, ctx, pool); v != 6 {
		t.Errorf("version = %d, want 6", v)
	}
	links, err := ListShortLinks(ctx, pool)
	if err != nil || len(links) != 1 || links[0].Title != "NAS" || links[0].URL != "https://nas.lan" {
		t.Errorf("links after upgrade = %+v, err %v", links, err)
	}
	if icons, err := ListLinkIcons(ctx, pool); err != nil || len(icons) != 0 {
		t.Errorf("icons after upgrade = %+v, err %v", icons, err)
	}
}

func TestLinkIcons(t *testing.T) {
	ctx, pool := newCheckDB(t)
	if err := SeedIfEmpty(ctx, pool); err != nil {
		t.Fatal(err)
	}
	export := func() string {
		t.Helper()
		data, err := Export(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(data)
		return string(out)
	}
	list := func() map[string]LinkIcon {
		t.Helper()
		icons, err := ListLinkIcons(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		return icons
	}
	save := func(source, contentType, content string) {
		t.Helper()
		if err := SaveLinkIcon(ctx, pool, source, contentType, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	before := export()

	save("https://a.example.com/favicon.ico", "image/png", "one")
	if _, err := pool.Exec(ctx, `UPDATE link_icons SET fetched_at = fetched_at - interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	old := list()["https://a.example.com/favicon.ico"]

	// The same address again: one row with the new content, type and time.
	save("https://a.example.com/favicon.ico", "image/gif", "two")
	icons := list()
	icon := icons["https://a.example.com/favicon.ico"]
	if len(icons) != 1 || icon.Hash == old.Hash || !icon.FetchedAt.After(old.FetchedAt) {
		t.Errorf("after saving again: %+v, was %+v", icons, old)
	}
	contentType, data, ok, err := GetLinkIcon(ctx, pool, icon.Hash)
	if err != nil || !ok || contentType != "image/gif" || string(data) != "two" {
		t.Errorf("get = %q %q %v, err %v", contentType, data, ok, err)
	}
	if _, _, ok, err := GetLinkIcon(ctx, pool, old.Hash); ok || err != nil {
		t.Errorf("unknown hash: ok %v, err %v; want false without an error", ok, err)
	}

	if export() != before {
		t.Error("stored icons changed the export")
	}

	// Another address with the same image shares the hash.
	save("https://b.example.com/favicon.ico", "image/gif", "two")
	if list()["https://b.example.com/favicon.ico"].Hash != icon.Hash {
		t.Error("the same image has two hashes")
	}
	if n, err := DeleteOtherLinkIcons(ctx, pool, []string{"https://b.example.com/favicon.ico", "https://c.example.com/x"}); n != 1 || err != nil {
		t.Errorf("deleted %d, err %v; want 1", n, err)
	}
	if icons := list(); len(icons) != 1 || icons["https://b.example.com/favicon.ico"].Hash == "" {
		t.Errorf("after delete: %+v, want b only", icons)
	}
	// No links at all: a nil slice deletes everything.
	if n, err := DeleteOtherLinkIcons(ctx, pool, nil); n != 1 || err != nil {
		t.Errorf("deleted %d, err %v; want 1", n, err)
	}
}
