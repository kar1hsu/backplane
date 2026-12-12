package migration

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStatusEmptyDatabaseIsReadOnly(t *testing.T) {
	db := setupMigrationTestDB(t)
	catalogExec(t, db, "PRAGMA query_only = ON")
	var out bytes.Buffer
	err := reportStatus(db, migrationSQL, &out)
	if err == nil || out.String() != "sqlite\t0001\t0001_init.sql\tpending\n" {
		t.Fatalf("empty database: status %q, error %v", out.String(), err)
	}
	if tables, err := db.Migrator().GetTables(); err != nil || len(tables) != 0 {
		t.Fatalf("expected no tables, got %v, error %v", tables, err)
	}
}

func TestStatusVerifiesMigrationHistory(t *testing.T) {
	db := setupMigrationTestDB(t)
	history, err := migrationSQL.ReadFile("sql/history.sql")
	if err != nil {
		t.Fatal(err)
	}
	const first = "sql/sqlite/schema/0001_base.sql"
	const second = "sql/sqlite/schema/0002_update.sql"
	files := fstest.MapFS{
		"sql/history.sql": {Data: history},
		first:             {Data: []byte("SELECT 1;\r\n")},
		second:            {Data: []byte("SELECT 2;\n")},
	}
	if err := applyMigrationFiles(db, files); err != nil {
		t.Fatal(err)
	}
	check := func(row1, row2 string) {
		t.Helper()
		catalogExec(t, db, "PRAGMA query_only = ON")
		var out bytes.Buffer
		err := reportStatus(db, files, &out)
		catalogExec(t, db, "PRAGMA query_only = OFF")
		want := "sqlite\t0001\t0001_base.sql\t" + row1 + "\nsqlite\t0002\t0002_update.sql\t" + row2 + "\n"
		if out.String() != want || (err == nil) != (row1 == "applied" && row2 == "applied") {
			t.Fatalf("status %q, error %v, want %q", out.String(), err, want)
		}
	}
	files[first].Data = []byte("SELECT 1;\n")
	check("applied", "applied")
	files[first].Data = []byte("SELECT 3;\n")
	check("mismatch", "applied")
	files[first].Data = []byte("SELECT 1;\n")
	delete(files, second)
	check("applied", "newer")
	files[second] = &fstest.MapFile{Data: []byte("SELECT 2;\n")}
	catalogExec(t, db, "UPDATE backplane_schema_migrations SET name = 'renamed.sql' WHERE version = 1")
	check("mismatch", "applied")
	catalogExec(t, db, "DELETE FROM backplane_schema_migrations WHERE version = 1")
	check("mismatch", "applied")
	catalogExec(t, db, "DELETE FROM backplane_schema_migrations")
	check("pending", "pending")
}

func TestStatusBrokenHistoryDoesNotReportPending(t *testing.T) {
	db := setupMigrationTestDB(t)
	catalogExec(t, db, "CREATE TABLE backplane_schema_migrations (version INTEGER)")
	var out bytes.Buffer
	if err := reportStatus(db, migrationSQL, &out); err == nil || !strings.Contains(err.Error(), "read migration history") || out.Len() > 0 {
		t.Fatalf("broken history: status %q, error %v", out.String(), err)
	}
}
