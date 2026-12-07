package vault

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
)

func TestBackupAndDiagnostics(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := os.MkdirAll(filepath.Join(paths.Skills, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Skills, "demo", "SKILL.md"), []byte("---\nname: demo\ndescription: demo\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Prompts, "writing"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Prompts, "writing", "p1.md"), []byte("# prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	svc.cfg.MarketSources = []config.MarketSource{{Name: "demo", URL: "https://example.com/index.json?token=secret"}}

	backup := filepath.Join(home, "backup.zip")
	if err := svc.writeBackup(backup); err != nil {
		t.Fatal(err)
	}
	assertZipEntries(t, backup, "manifest.json", "config.json", "data.sqlite", "prompts/writing/p1.md")
	assertNoZipEntry(t, backup, "skills/")

	diag := filepath.Join(home, "diag.zip")
	if err := svc.writeDiagnostics(diag); err != nil {
		t.Fatal(err)
	}
	assertZipEntries(t, diag, "manifest.json", "config.json")
	raw := readZipEntry(t, diag, "config.json")
	if string(raw) == "" || strings.Contains(string(raw), "secret") {
		t.Fatalf("diagnostics config should be redacted: %s", raw)
	}
}

func assertZipEntries(t *testing.T, path string, names ...string) {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	found := map[string]bool{}
	for _, file := range reader.File {
		found[file.Name] = true
	}
	for _, name := range names {
		if !found[name] {
			t.Fatalf("zip missing %s; got %v", name, found)
		}
	}
}

func assertNoZipEntry(t *testing.T, path, prefix string) {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name == prefix || len(file.Name) >= len(prefix) && file.Name[:len(prefix)] == prefix {
			t.Fatalf("zip should not contain %s", file.Name)
		}
	}
}

func readZipEntry(t *testing.T, path, name string) []byte {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		raw, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	t.Fatalf("zip missing %s", name)
	return nil
}

func TestExportBackupToFolderAndPrune(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := os.MkdirAll(filepath.Join(paths.Skills, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Skills, "demo", "SKILL.md"), []byte("---\nname: demo\ndescription: demo\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(home, "external-backup")
	if _, err := svc.ExportBackupToFolder(""); err == nil {
		t.Fatal("空目录应被拒绝")
	}

	result, err := svc.ExportBackupToFolder(dir)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if result.Path == "" {
		t.Fatal("导出应返回路径")
	}
	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}

	// 目录放在应用数据内应被拒绝，避免备份和源数据互相覆盖
	if _, err := svc.ExportBackupToFolder(paths.AppDir); err == nil {
		t.Fatal("应用数据目录内的备份应被拒绝")
	}

	// 保留 2 份：造 4 个旧包，清理后应只剩最新的 2 份
	svc.cfgMu.Lock()
	svc.cfg.BackupDir = dir
	svc.cfg.BackupKeep = 2
	svc.cfgMu.Unlock()
	for _, stamp := range []string{"20200101-000001", "20200101-000002", "20200101-000003", "20200101-000004"} {
		name := filepath.Join(dir, "xin-skill-vault-backup-"+stamp+".zip")
		if err := os.WriteFile(name, []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := svc.CleanupBackups()
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if removed != 3 {
		t.Fatalf("应清理 3 份（4 旧 + 1 新 保留 2），实际 %d", removed)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("清理后应剩 2 份，实际 %d", len(entries))
	}
}

func TestExportBackupToFolderRejectsInsideSkills(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ExportBackupToFolder(filepath.Join(paths.Skills, "backup")); err == nil {
		t.Fatal("技能库内的备份目录应被拒绝")
	}
}

func TestExportBackupToFolderRejectsSystemPath(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	// 备份会写进这个目录，并按保留份数删旧包；
	// 盘符根与系统目录都不该成为目标。
	root := filepath.VolumeName(home) + string(filepath.Separator)
	if !isFilesystemRoot(root) {
		t.Skipf("无法构造文件系统根：%s", root)
	}
	if _, err := svc.ExportBackupToFolder(root); err == nil {
		t.Fatalf("文件系统根 %s 应被拒绝", root)
	}

	win := filepath.Join(root, "Windows")
	if isSystemPath(win) {
		if _, err := svc.ExportBackupToFolder(win); err == nil {
			t.Fatalf("系统目录 %s 应被拒绝", win)
		}
	}
}

func TestCleanupBackupsRejectsSystemPath(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	root := filepath.VolumeName(home) + string(filepath.Separator)
	svc.cfgMu.Lock()
	svc.cfg.BackupDir = root
	svc.cfg.BackupKeep = 2
	svc.cfgMu.Unlock()

	if _, err := svc.CleanupBackups(); err == nil {
		t.Fatalf("清理不应在 %s 上执行", root)
	}
}
