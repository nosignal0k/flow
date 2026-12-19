package migrations

import "embed"

// FS embeds all SQL database migrations for flow.
//
//go:embed *.sql
var FS embed.FS
