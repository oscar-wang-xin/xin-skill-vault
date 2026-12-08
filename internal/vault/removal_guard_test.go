package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
)

// 最底层删除函数不能删受保护目录本身，也不能删它们的祖先。
func TestRemoveAgentSkillPathRejectsProtectedDirs(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	cases := []struct {
		name string
		path string
	}{
		{"主目录", paths.Home},
		{"技能库", paths.Skills},
		{"应用数据", paths.AppDir},
		{"主目录的上级", filepath.Dir(paths.Home)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 先确保目录真实存在，才能验证「被拒绝之后仍然在」。
			if err := os.MkdirAll(tc.path, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := removeAgentSkillPath(tc.path); err == nil {
				t.Fatalf("deleting %s should be refused", tc.path)
			}
			if _, err := os.Stat(tc.path); err != nil {
				t.Fatalf("%s should still exist: %v", tc.path, err)
			}
		})
	}
}

// Agent 技能目录通常就在主目录下，删除它必须被允许。
func TestRemoveAgentSkillPathAllowsNestedAgentDir(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	nested := filepath.Join(paths.Home, ".claude", "skills", "demo")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "SKILL.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := removeAgentSkillPath(nested); err != nil {
		t.Fatalf("nested agent dir should be removable: %v", err)
	}
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("nested dir should be gone: %v", err)
	}
}

// 相对路径与文件系统根同样拒绝。
func TestRemoveAgentSkillPathRejectsBadPaths(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	for _, path := range []string{"", "relative/dir", string(filepath.Separator)} {
		if path == "" {
			continue // 空路径在 Lstat 阶段就会失败，这里只验证非空场景
		}
		if err := removeAgentSkillPath(path); err == nil {
			t.Fatalf("%q should be refused", path)
		}
	}
}
