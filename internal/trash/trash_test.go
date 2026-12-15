package trash

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanPathsDropsDuplicatesAndEmpty(t *testing.T) {
	got := cleanPaths([]string{"/a/b", "/a/b", "", ".", "/c"})
	want := []string{filepath.Clean("/a/b"), filepath.Clean("/c")}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestValidatePathRejectsRelative(t *testing.T) {
	if err := validatePath("relative/dir"); err == nil {
		t.Fatal("expected an error for a relative path")
	}
}

func TestValidatePathRejectsFilesystemRoot(t *testing.T) {
	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	if err := validatePath(root); err == nil {
		t.Fatalf("expected an error for the filesystem root %q", root)
	}
}

func TestValidatePathRejectsMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if err := validatePath(missing); err == nil {
		t.Fatal("expected an error for a missing path")
	}
}

func TestPathSizeSumsTree(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.txt"), make([]byte, 250), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := PathSize(dir); got != 350 {
		t.Fatalf("PathSize = %d, want 350", got)
	}
	if got := TotalSize([]string{dir, filepath.Join(dir, "a.txt")}); got != 450 {
		t.Fatalf("TotalSize = %d, want 450", got)
	}
}

func TestMoveEmptyBatchIsNoop(t *testing.T) {
	res, err := Move(nil)
	if err != nil {
		t.Fatalf("Move(nil) error = %v", err)
	}
	if !res.OK() || res.Count() != 0 {
		t.Fatalf("expected an empty result, got %+v", res)
	}
}

// 批量里有一条路径已经不存在时，前面合法的那条也不能被移走。
func TestMoveRejectsWholeBatchWhenOnePathIsMissing(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(good, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Move([]string{good, filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("expected the batch to be rejected")
	}
	if _, err := os.Stat(good); err != nil {
		t.Fatal("a rejected batch must leave every path in place")
	}
}

// 批量里混进盘符根时同样整批拒绝。
func TestMoveRejectsWholeBatchWhenOnePathIsRoot(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(good, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	if _, err := Move([]string{good, root}); err == nil {
		t.Fatal("expected the batch to be rejected")
	}
	if _, err := os.Stat(good); err != nil {
		t.Fatal("a rejected batch must leave every path in place")
	}
}

func TestResultReportsFailures(t *testing.T) {
	res := Result{
		Moved:  []string{"/a"},
		Failed: []Failure{{Path: "/b", Err: errors.New("locked")}},
	}
	if res.OK() {
		t.Fatal("OK must be false when anything failed")
	}
	if res.Count() != 1 {
		t.Fatalf("Count = %d, want 1", res.Count())
	}
}

func TestMoveRejectsRelativePathBeforeTouchingAnything(t *testing.T) {
	if _, err := Move([]string{"relative/dir"}); err == nil {
		t.Fatal("expected Move to reject a relative path")
	}
}
