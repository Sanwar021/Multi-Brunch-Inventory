package migrations

import "embed"

// Files embeds all SQL up/down migrations for runtime and test execution.
//
//go:embed *.sql
var Files embed.FS
