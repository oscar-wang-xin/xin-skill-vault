package db

import (
	"io/fs"
	"path/filepath"
	"testing"
)

// expectedSchema 由迁移文件数量推导，新增迁移时不必改这里。
func expectedSchema(t *testing.T) int {
	t.Helper()
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func TestMigrateIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	want := expectedSchema(t)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	v, err := SchemaVersion(conn)
	if err != nil || v != want {
		t.Fatalf("schema = %d, want %d, err = %v", v, want, err)
	}
	if err := Migrate(conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	v, _ = SchemaVersion(conn)
	if v != want {
		t.Fatalf("schema changed after second migrate: %d", v)
	}

	var tables int
	if err := conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('skills','agents','projects','prompts')").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 4 {
		t.Fatalf("expected core tables, got %d", tables)
	}
}

func TestForeignKeysEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	var enabled int
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if enabled != 1 {
		t.Fatalf("foreign_keys = %d, want 1", enabled)
	}
}
