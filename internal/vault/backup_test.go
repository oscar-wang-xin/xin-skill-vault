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
