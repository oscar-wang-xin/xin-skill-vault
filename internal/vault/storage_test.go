package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
)

// 存储占用按目录实际内容算；链接不重复计数。
func TestStorageUsageCountsDiskContent(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	usage := svc.GetStorageUsage()
	if usage.Skills <= 0 {
		t.Fatalf("技能库占用应大于 0：%+v", usage)
	}
	if usage.Total < usage.Skills {
		t.Fatalf("合计应不小于单项：%+v", usage)
	}
	if usage.SkillsPath == "" || usage.AppPath == "" {
		t.Fatalf("路径字段缺失：%+v", usage)
	}
}

// 提示词目录填成 ~ 开头时也要统计到：WalkDir 不识别 ~，必须先展开。
func TestStorageUsageExpandsHomeInPromptRoot(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	if err := os.MkdirAll(paths.Prompts, 0o755); err != nil {
		t.Fatal(err)
	}
	// 一版提示词文件，占几百字节。
	body := "---\nid: p_t\ncategory: 测试\nversion: 1\n---\n\n" + strings.Repeat("正文", 120) + "\n"
	if err := os.WriteFile(filepath.Join(paths.Prompts, "p_t-v1.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	svc.cfg.PromptRoot = "~/.xin/prompts"

	usage := svc.GetStorageUsage()
	if usage.Prompts <= 0 {
		t.Fatalf("~ 开头的提示词目录没有被展开：%+v", usage)
	}
	if !strings.Contains(usage.PromptsPath, home) {
		t.Fatalf("返回的提示词路径应是绝对路径，得到 %q", usage.PromptsPath)
	}
}

// 回收站条目超过保留期后，打开回收站时被清掉。
func TestPurgeExpiredTrash(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	old := filepath.Join(paths.DisabledSkills, "old-skill")
	fresh := filepath.Join(paths.DisabledSkills, "fresh-skill")
	for _, dir := range []string{old, fresh} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().AddDate(0, 0, -10)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}

	svc.purgeExpiredTrash(7)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("超期条目应被清理")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("未超期条目不应被清理")
	}

	// 0 表示永久保留：不再动任何东西。
	svc.purgeExpiredTrash(0)
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("保留天数为 0 时不应清理")
	}
}
