// Package migrations contém as migrações SQL embutidas do servidor DMC.
package migrations

import "embed"

// FS contém os arquivos SQL versionados aplicados pelo servidor na inicialização.
//
//go:embed *.sql
var FS embed.FS
