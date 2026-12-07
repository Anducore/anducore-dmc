package database

import "testing"

func TestMigrateIsIdempotent(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	defer db.Close()

	if err := Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	if err := Migrate(t.Context(), db); err != nil {
		t.Fatalf("reaplicar migrações: %v", err)
	}

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("contar migrações: %v", err)
	}
	if count == 0 {
		t.Fatal("nenhuma migração registrada")
	}
}

func TestSplitSQL(t *testing.T) {
	statements := splitSQL("CREATE TABLE a(value TEXT); INSERT INTO a VALUES ('x;y');")
	if len(statements) != 2 {
		t.Fatalf("quantidade de statements=%d", len(statements))
	}
}
