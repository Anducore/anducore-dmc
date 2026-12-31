// Package database inicializa SQLite e aplica migrações embutidas.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/migrations"
	_ "modernc.org/sqlite"
)

// Open abre o banco SQLite e aplica os PRAGMAs definidos na baseline técnica.
func Open(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("criar diretório do banco: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("abrir sqlite: %w", err)
	}

	// SQLite permite apenas uma escrita por vez. Um pool pequeno evita erros
	// intermitentes de lock no bootstrap; a concorrência será reavaliada em benchmark.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	pragmas := []string{
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("aplicar %s: %w", pragma, err)
		}
	}

	return db, nil
}

func migrationNames() ([]string, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("listar migrações embutidas: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// KnownMigrationVersions retorna os identificadores das migrações embutidas na
// versão atual do servidor, em ordem de aplicação.
func KnownMigrationVersions() ([]string, error) {
	return migrationNames()
}

// Migrate aplica arquivos .sql embutidos em ordem lexicográfica.
func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("criar schema_migrations: %w", err)
	}

	names, err := migrationNames()
	if err != nil {
		return err
	}

	for _, name := range names {
		applied, err := migrationApplied(ctx, db, name)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		if err := applyMigration(ctx, db, name); err != nil {
			return err
		}
	}
	return nil
}

func migrationApplied(ctx context.Context, db *sql.DB, version string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("consultar migração %s: %w", version, err)
	}
	return count > 0, nil
}

func applyMigration(ctx context.Context, db *sql.DB, name string) error {
	data, err := migrations.FS.ReadFile(name)
	if err != nil {
		return fmt.Errorf("ler migração %s: %w", name, err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar transação da migração %s: %w", name, err)
	}
	defer tx.Rollback()

	for _, statement := range splitSQL(string(data)) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("executar migração %s: %w", name, err)
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)", name, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("registrar migração %s: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmar migração %s: %w", name, err)
	}
	return nil
}

// splitSQL separa statements simples respeitando aspas. As migrações iniciais
// não contêm triggers ou procedures com semicolons internos.
func splitSQL(input string) []string {
	var statements []string
	var current strings.Builder
	var quote rune

	for _, r := range input {
		switch {
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == r:
			quote = 0
		}

		if r == ';' && quote == 0 {
			if statement := strings.TrimSpace(current.String()); statement != "" {
				statements = append(statements, statement)
			}
			current.Reset()
			continue
		}
		current.WriteRune(r)
	}
	if statement := strings.TrimSpace(current.String()); statement != "" {
		statements = append(statements, statement)
	}
	return statements
}
