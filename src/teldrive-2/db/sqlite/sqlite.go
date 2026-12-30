// Package sqlite embeds the SQLite schema migrations shipped inside the
// teldrive binary.
package sqlite

import "embed"

// Files contains every migration under migrations/, applied in name order.
//
//go:embed migrations/*.sql
var Files embed.FS
