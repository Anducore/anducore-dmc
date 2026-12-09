// Package migrations embute as migrações PostgreSQL do portal comercial.
package migrations

import "embed"

// FS contém os arquivos SQL versionados do portal.
//
//go:embed *.sql
var FS embed.FS
