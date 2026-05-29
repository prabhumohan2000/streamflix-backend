// Package backend exposes the embedded frontend assets and SQL migrations
// to the rest of the program. Declared at module root so go:embed can
// reach the sibling frontend/ and migrations/ directories.
package backend

import "embed"

//go:embed all:frontend
var FrontendFS embed.FS

//go:embed migrations/*.sql
var MigrationsFS embed.FS
