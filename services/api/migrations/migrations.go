// Package migrations holds the SQL files that build the database, in file name order.
package migrations

import "embed"

// Files is every migration, embedded so the api binary carries its own schema.
//
//go:embed *.sql
var Files embed.FS
