//go:build windows

package trash

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMoveFileToTrash touches the real recycle bin, so it only runs when
// asked for. CI and normal `go test ./...` skip it.
func TestMoveFileToTrash(t *testing.T) {
	if os.Getenv("XSV_TRASH_TEST") == "" {
		t.Skip("set XSV_TRASH_TEST=1 to exercise the real recycle bin")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "xsv-trash-test.txt")
	if err := os.WriteFile(file, []byte("moved by internal/trash test"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Move([]string{file})
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if len(res.Moved) != 1 || !res.OK() {
		t.Fatalf("expected one moved entry, got %+v", res)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("file still exists after Move: %v", err)
	}
}

func TestMoveDirectoryToTrash(t *testing.T) {
	if os.Getenv("XSV_TRASH_TEST") == "" {
		t.Skip("set XSV_TRASH_TEST=1 to exercise the real recycle bin")
	}
	dir := t.TempDir()
	nested := filepath.Join(dir, "xsv-trash-dir")
	if err := os.MkdirAll(filepath.Join(nested, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "inner", "a.bin"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Move([]string{nested})
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if !res.OK() {
		t.Fatalf("expected success, got %+v", res)
	}
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("directory still exists after Move: %v", err)
	}
}

func TestVolumeRoot(t *testing.T) {
	got := volumeRoot(`C:\Users\x\a.txt`)
	if got != `C:\` {
		t.Fatalf("volumeRoot = %q, want %q", got, `C:\`)
	}
}
