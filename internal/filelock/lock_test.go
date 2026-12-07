package filelock

import (
	"path/filepath"
	"testing"
)

func TestLockPathExcludesSecondHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.lock")
	first, err := LockPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockPath(path); err == nil {
		t.Fatal("second lock should fail")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := LockPath(path)
	if err != nil {
		t.Fatalf("lock after close: %v", err)
	}
	_ = second.Close()
}
