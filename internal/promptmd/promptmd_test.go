package promptmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// P0-3：promptmd.Parse 入口用 Lstat 拒绝符号链接，绝不跟随读到外部文件。
func TestParseRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("---\nid: secret\ntitle: 外部\n---\n\n外部机密\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("当前环境无法创建符号链接: %v", err)
	}
	if _, err := Parse(link); err == nil {
		t.Fatal("Parse should refuse symlink")
	}
}

// P1-2：注释所述新建校验行为（Lstat 冲突检测 + 写后哈希校验）回归。
func TestWriteAtomicNewRejectsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "p-v1.md")
	if err := WriteAtomic(path, []byte("first"), ""); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(path, []byte("second"), ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("new write over existing file: err=%v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "first" {
		t.Fatalf("existing content changed: %q, err=%v", got, err)
	}
	// 带旧哈希的正常更新仍可写入。
	if err := WriteAtomic(path, []byte("third"), HashBytes(got)); err != nil {
		t.Fatal(err)
	}
}
