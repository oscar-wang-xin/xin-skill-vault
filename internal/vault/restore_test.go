package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/db"
)

func TestApplyPendingRestore(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := paths.EnsureAppDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Prompts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Prompts, "stale.md"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default(paths.Prompts)
	if err := config.Save(paths.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(paths.AppDir, "cache", pendingRestoreDir)
	if err := os.MkdirAll(pending, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec("VACUUM INTO ?", filepath.Join(pending, "data.sqlite")); err != nil {
		t.Fatal(err)
	}
	srcConfig, err := os.ReadFile(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "config.json"), srcConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(map[string]any{"kind": "backup", "version": "test", "schema": 11})
	if err := os.WriteFile(filepath.Join(pending, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pending, "prompts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "prompts", "fresh.md"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if err := applyPendingRestore(paths); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("pending restore dir should be removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "stale.md")); !os.IsNotExist(err) {
		t.Fatalf("stale prompt should be removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "fresh.md")); err != nil {
		t.Fatalf("restored prompt missing: %v", err)
	}
	backups, err := filepath.Glob(filepath.Join(paths.AppDir, "trash", "restore-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("restore backup dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backups[0], filepath.Base(paths.DBFile))); err != nil {
		t.Fatalf("old database was not backed up: %v", err)
	}
	conn, err := db.Open(paths.DBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// 具体版本随迁移增长，这里只要求恢复后是一个完成迁移的库。
	version, err := db.SchemaVersion(conn)
	if err != nil || version <= 0 {
		t.Fatalf("schema = %d, err = %v", version, err)
	}
}

func TestValidateRestoreDBRejectsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.sqlite")
	if err := os.WriteFile(path, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateRestoreDB(path, appdir.At(t.TempDir())); err == nil {
		t.Fatal("expected invalid backup db to be rejected")
	}
}
