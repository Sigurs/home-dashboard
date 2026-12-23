package links

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sigurs/home-dashboard/internal/store"
)

// iconSrcs returns the icon addresses on the index page, in page order.
func iconSrcs(t *testing.T) []string {
	t.Helper()
	rec := get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `loading="lazy"`) {
		t.Error("the page still loads icons lazily")
	}
	var out []string
	for _, img := range strings.Split(body, `<img class="icon"`)[1:] {
		_, rest, _ := strings.Cut(img, `src="`)
		src, _, _ := strings.Cut(rest, `"`)
		out = append(out, src)
	}
	return out
}

func TestIndexUsesStoredIcons(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	group, err := store.CreateBookmarkGroup(ctx, testPool, "G")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stored", "missing"} {
		if _, err := store.CreateShortLink(ctx, testPool, name, "https://"+name+".example.com/app", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateBookmark(ctx, testPool, group.ID, name, "https://mark.example.com", "",
			"https://"+name+".example.com/icon.png"); err != nil {
			t.Fatal(err)
		}
	}
	direct := []string{
		"https://stored.example.com/favicon.ico", "https://missing.example.com/favicon.ico",
		"https://stored.example.com/icon.png", "https://missing.example.com/icon.png",
	}
	want := func(when string, srcs ...string) {
		t.Helper()
		if got := iconSrcs(t); fmt.Sprint(got) != fmt.Sprint(srcs) {
			t.Errorf("%s: icons = %q, want %q", when, got, srcs)
		}
	}
	want("nothing stored", direct...)

	save := func(source, content string) string {
		t.Helper()
		if err := store.SaveLinkIcon(ctx, testPool, source, "image/png", []byte(content)); err != nil {
			t.Fatal(err)
		}
		stored, err := store.ListLinkIcons(ctx, testPool)
		if err != nil {
			t.Fatal(err)
		}
		return "/icons/" + stored[source].Hash
	}
	link, mark := save(direct[0], "link"), save(direct[2], "mark")
	want("two stored", link, direct[1], mark, direct[3])

	changed := save(direct[0], "changed")
	if changed == link {
		t.Error("a different image has the same address")
	}
	want("one changed", changed, direct[1], mark, direct[3])

	// A failed query costs the copies, not the page.
	if _, err := testPool.Exec(ctx, `ALTER TABLE link_icons RENAME TO link_icons_away`); err != nil {
		t.Fatal(err)
	}
	defer testPool.Exec(ctx, `ALTER TABLE link_icons_away RENAME TO link_icons`)
	want("failed query", direct...)
}

func TestLinkChangesSignalIconFetcher(t *testing.T) {
	resetTables(t)
	ctx := context.Background()
	link, err := store.CreateShortLink(ctx, testPool, "Link", "https://link.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateBookmarkGroup(ctx, testPool, "G")
	if err != nil {
		t.Fatal(err)
	}
	mark, err := store.CreateBookmark(ctx, testPool, group.ID, "Mark", "https://mark.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	signalled := func() bool {
		select {
		case <-refreshIcons:
			return true
		default:
			return false
		}
	}
	signalled() // an earlier test can have left one

	good := url.Values{"title": {"T"}, "url": {"https://t.example.com"}, "group_id": {fmt.Sprint(group.ID)}}
	bad := url.Values{"title": {"T"}, "url": {"javascript:alert(1)"}, "group_id": {fmt.Sprint(group.ID)}}
	for _, tc := range []struct {
		path      string
		good, bad url.Values
	}{
		{"/shortlinks", good, bad},
		{fmt.Sprintf("/shortlinks/%d", link.ID), good, bad},
		{"/bookmarks", good, bad},
		{fmt.Sprintf("/bookmarks/%d", mark.ID), good, bad},
		{"/api/import", url.Values{"json": {`{"shortlinks":[],"groups":[]}`}}, url.Values{"json": {`{`}}},
	} {
		postForm(t, tc.path, tc.bad)
		if signalled() {
			t.Errorf("%s: a rejected change sent a signal", tc.path)
		}
		postForm(t, tc.path, tc.good)
		if !signalled() {
			t.Errorf("%s: a stored change sent no signal", tc.path)
		}
	}
}
