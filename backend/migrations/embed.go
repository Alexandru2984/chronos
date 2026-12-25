// Package migrations embeds versioned SQL migration files.
package migrations

import "embed"

// FS contains all versioned SQL migration files.
//
//go:embed *.sql
var FS embed.FS
