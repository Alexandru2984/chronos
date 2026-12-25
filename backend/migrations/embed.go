package migrations

import "embed"

// Files holds all versioned SQL migration files embedded into the binary.
//
//go:embed *.sql
var Files embed.FS
