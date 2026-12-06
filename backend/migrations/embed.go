// Package migrations embeds the SQL migrations so they ship inside the binary and tests can apply
// exactly the same files. Files are append-only once released: add a new NNN_name.sql, never edit one.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
