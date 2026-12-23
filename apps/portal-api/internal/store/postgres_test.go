package store

import (
	"strings"
	"testing"
)

func TestSplitSQLIgnoresSemicolonInLineComment(t *testing.T) {
	input := `-- comentário com ; ponto e vírgula no meio
ALTER TABLE accounts ADD COLUMN flag INTEGER;
-- outro comentário; ainda comentário
CREATE TABLE t (id TEXT);`
	statements := splitSQL(input)
	if len(statements) != 2 {
		t.Fatalf("esperava 2 statements, obtive %d: %v", len(statements), statements)
	}
	if !strings.HasPrefix(statements[0], "ALTER TABLE") {
		t.Fatalf("primeiro statement inesperado: %q", statements[0])
	}
	if !strings.HasPrefix(statements[1], "CREATE TABLE") {
		t.Fatalf("segundo statement inesperado: %q", statements[1])
	}
}

func TestSplitSQLSemicolonInsideString(t *testing.T) {
	statements := splitSQL(`INSERT INTO t (v) VALUES ('a;b'); SELECT 1;`)
	if len(statements) != 2 {
		t.Fatalf("esperava 2 statements, obtive %d: %v", len(statements), statements)
	}
}
