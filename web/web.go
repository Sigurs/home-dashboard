// Package web embeds the page templates and static files.
//
// go:embed can only reference files inside the package's own directory, so
// the embed lives here (at the repo root, next to templates/ and static/)
// and internal/web imports this package.
package web

import "embed"

// FS contains templates/ and static/ from the repository root.
//
//go:embed templates static
var FS embed.FS
