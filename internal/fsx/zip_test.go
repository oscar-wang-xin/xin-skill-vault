package fsx

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range entries {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0o644)
		w, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractZip(t *testing.T) {
	archive := writeZip(t, map[string]string{
		"skill/SKILL.md":  "---\nname: Demo\n---\n",
		"skill/notes.txt": "hello",
	})
	dest := filepath.Join(t.TempDir(), "out")
	result, err := ExtractZip(archive, dest, DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 2 {
		t.Fatalf("files = %d", result.Files)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "skill", "SKILL.md")); err != nil || len(data) == 0 {
		t.Fatalf("extracted file missing: %v", err)
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	archive := writeZip(t, map[string]string{"../evil.txt": "nope"})
	if _, err := ExtractZip(archive, t.TempDir(), DefaultZipLimits); err == nil {
		t.Fatal("expected traversal error")
	}
}

func TestExtractZipRejectsAbsolute(t *testing.T) {
	archive := writeZip(t, map[string]string{"/etc/evil": "nope"})
	if _, err := ExtractZip(archive, t.TempDir(), DefaultZipLimits); err == nil {
		t.Fatal("expected absolute path error")
	}
}

func TestExtractZipRejectsSymlink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "link"}
	header.SetMode(os.ModeSymlink | 0o777)
	w, _ := writer.CreateHeader(header)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = writer.Close()
	_ = file.Close()

	if _, err := ExtractZip(path, t.TempDir(), DefaultZipLimits); err == nil {
		t.Fatal("expected symlink error")
	}
}

func TestExtractZipSkipSymlinks(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "skip.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "link"}
	header.SetMode(os.ModeSymlink | 0o777)
	if _, err := zw.CreateHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create("SKILL.md"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := ExtractZipSkipSymlinks(archive, filepath.Join(dir, "out"), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 1 {
		t.Fatalf("files = %d, want 1", result.Files)
	}
}
