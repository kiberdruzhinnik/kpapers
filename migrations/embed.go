// Package migrations embeds the SQL migrations shared by the Rust baseline and Go API.
package migrations

import "embed"

// FS contains the numbered schema migrations.
//
//go:embed *.sql
var FS embed.FS
