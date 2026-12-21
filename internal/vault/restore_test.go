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

// 恢复时遗留在 AppDir 的 -wal / -shm 属于被替换的旧库：
// 必须一起移走，否则新库启动时会拿它回放，把旧页写进恢复后的数据。
func TestApplyPendingRestoreMovesStaleWAL(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := paths.EnsureAppDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Prompts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(paths.ConfigFile, config.Default(paths.Prompts)); err != nil {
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
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}

	// 模拟旧库留下的 WAL / SHM。
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.WriteFile(paths.DBFile+suffix, []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyPendingRestore(paths); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Lstat(paths.DBFile + suffix); !os.IsNotExist(err) {
			t.Fatalf("stale %s should not be next to the restored db: %v", suffix, err)
		}
	}
	backups, err := filepath.Glob(filepath.Join(paths.AppDir, "trash", "restore-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("restore backup dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backups[0], filepath.Base(paths.DBFile)+"-wal")); err != nil {
		t.Fatalf("old wal should be kept in the backup dir: %v", err)
	}
}

// 每个 pending 只应用一次：恢复后新增的数据不能被下次启动再覆盖一遍。
func TestApplyPendingRestoreRunsOnce(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := paths.EnsureAppDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Prompts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(paths.ConfigFile, config.Default(paths.Prompts)); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(paths.AppDir, "cache", pendingRestoreDir)
	if err := os.MkdirAll(filepath.Join(pending, "prompts"), 0o700); err != nil {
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
	if err := os.WriteFile(filepath.Join(pending, "prompts", "restored.md"), []byte("from backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if err := applyPendingRestore(paths); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("pending restore dir should be retired: %v", err)
	}

	// 恢复之后用户新增的内容，第二次启动不能再被覆盖。
	added := filepath.Join(paths.Prompts, "after-restore.md")
	if err := os.WriteFile(added, []byte("added later"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyPendingRestore(paths); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(added)
	if err != nil || string(raw) != "added later" {
		t.Fatalf("second apply must be a no-op: %q, err = %v", raw, err)
	}
	// 也不该再生成一个备份目录。
	backups, err := filepath.Glob(filepath.Join(paths.AppDir, "trash", "restore-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected exactly one restore backup dir, got %v (%v)", backups, err)
	}
}
