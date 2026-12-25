// Package migrations embeds the versioned SQL migration files.
package migrations

import "embed"

// FS contains versioned *.sql migrations applied in lexical filename order.
//
//go:embed *.sql
var FS embed.FS
