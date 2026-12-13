// Package migrations embeds the SQL migration files (PLAN.md §5).
//
// go:embed can only reference files inside the package's own directory, so
// this package lives in migrations/ next to the .sql files and internal/store
// imports it — the same arrangement as the root web package.
package migrations

import (
	"embed"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

//go:embed *.sql
var files embed.FS

// Migration is one embedded migration file.
type Migration struct {
	Version int    // the leading number of the file name
	Name    string // file name, e.g. "001_init.sql"
	SQL     string
}

// All returns the embedded migrations sorted by version. File names must
// start with their number ("001_init.sql"); a file that doesn't is an error,
// so a misnamed migration can never be silently skipped.
func All() ([]Migration, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	var out []Migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("migrations: %s: name must start with its number, e.g. 001_init.sql", name)
		}
		version, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("migrations: %s: %w", name, err)
		}
		sql, err := files.ReadFile(path.Join(".", name))
		if err != nil {
			return nil, fmt.Errorf("migrations: %s: %w", name, err)
		}
		out = append(out, Migration{Version: version, Name: name, SQL: string(sql)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}
