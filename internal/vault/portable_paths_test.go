package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
)

// 便携布局下技能库、提示词都在 data 内，与应用数据目录重叠。
// 这些测试锁住「默认目录必须放行」，否则便携版改任何设置都会失败。
func TestSafePromptRootAcceptsPortableDefault(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "XinSkillVault", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	paths := appdir.Portable(dataDir)

	got, err := safePromptRoot(paths, paths.Prompts, false)
	if err != nil {
		t.Fatalf("便携模式的默认提示词目录应被接受，得到 %v", err)
	}
	if !samePath(got, paths.Prompts) {
		t.Fatalf("返回路径 = %q，期望 %q", got, paths.Prompts)
	}

	// 恢复分支同样要能接受默认目录（备份里存的就是它）。
	if _, err := safePromptRoot(paths, paths.Prompts, true); err != nil {
		t.Fatalf("便携模式恢复默认提示词目录应被接受，得到 %v", err)
	}
}

// 只放行默认目录；用户显式指向 data 内的其他位置仍要拒绝。
func TestSafePromptRootPortableStillRejectsOtherPathsInsideData(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "XinSkillVault", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	paths := appdir.Portable(dataDir)

	for _, bad := range []string{
		filepath.Join(dataDir, "cache"),
		filepath.Join(dataDir, "skills"),
		filepath.Join(dataDir, "prompts", "nested"),
	} {
		if _, err := safePromptRoot(paths, bad, false); err == nil {
			t.Fatalf("%q 位于应用数据目录内，应被拒绝", bad)
		}
	}
}

// 完整走一遍用户会碰到的路径：便携布局启动 → 点「默认」把提示词目录填成
// data/prompts → 保存。修复前这里会被路径校验拒掉。
func TestSaveConfigAcceptsPortableDefaultPromptRoot(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "XinSkillVault", "data")
	paths := appdir.Portable(dataDir)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.ServiceShutdown() })

	if got := svc.DefaultPromptRoot(); !samePath(got, paths.Prompts) {
		t.Fatalf("默认提示词目录 = %q，期望 %q", got, paths.Prompts)
	}

	cfg := svc.GetConfig()
	cfg.PromptRoot = svc.DefaultPromptRoot()
	if _, err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("便携模式保存默认提示词目录应成功，得到 %v", err)
	}
	if got := svc.GetConfig().PromptRoot; !samePath(got, paths.Prompts) {
		t.Fatalf("保存后 PromptRoot = %q", got)
	}
}
