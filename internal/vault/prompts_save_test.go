package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/ipc"
)

// 普通保存覆盖当前版本，不新增版本记录。
func TestUpdatePromptOverwritesCurrentVersion(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "覆盖保存", Category: "测试", Body: "第一版正文",
	})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "覆盖保存", Category: "测试", Body: "第二版正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Versions) != 1 {
		t.Fatalf("普通保存不应新增版本，当前有 %d 个", len(saved.Versions))
	}
	if saved.Version != 1 {
		t.Fatalf("version = %d, want 1", saved.Version)
	}
	if !strings.Contains(saved.Body, "第二版正文") {
		t.Fatalf("body = %q", saved.Body)
	}
}

// 显式要求新版本时才递增。
func TestUpdatePromptNewVersionBumpsVersion(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "新增版本", Category: "测试", Body: "第一版正文",
	})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "新增版本", Category: "测试", Body: "第二版正文", NewVersion: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Versions) != 2 {
		t.Fatalf("versions = %d, want 2", len(saved.Versions))
	}
	if saved.Version != 2 {
		t.Fatalf("version = %d, want 2", saved.Version)
	}
	// 最新版本排在最前。
	if saved.Versions[0].Tag != "v2" || !strings.Contains(saved.Versions[0].Body, "第二版正文") {
		t.Fatalf("latest version = %+v", saved.Versions[0])
	}
}

// 覆盖指定版本，不影响其他版本。
func TestUpdatePromptOverwritesGivenTag(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "指定版本", Category: "测试", Body: "第一版正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "指定版本", Category: "测试", Body: "第二版正文", NewVersion: true,
	}); err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "指定版本", Category: "测试", Body: "改回第一版", Tag: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Versions) != 2 {
		t.Fatalf("versions = %d, want 2", len(saved.Versions))
	}
	var v1, v2 string
	for _, v := range saved.Versions {
		switch v.Tag {
		case "v1":
			v1 = v.Body
		case "v2":
			v2 = v.Body
		}
	}
	if !strings.Contains(v1, "改回第一版") {
		t.Fatalf("v1 body = %q", v1)
	}
	if !strings.Contains(v2, "第二版正文") {
		t.Fatalf("v2 body = %q", v2)
	}
}

// 分类变化时旧文件要删掉，不能两个目录各留一份。
func TestUpdatePromptCategoryChangeMovesFile(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "换分类", Category: "原分类", Body: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(svc.promptRoot(), "原分类", created.ID+"-v1.md")
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("expected file at %s: %v", oldPath, err)
	}

	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "换分类", Category: "新分类", Body: "正文",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old file should be removed, stat err = %v", err)
	}
	newPath := filepath.Join(svc.promptRoot(), "新分类", created.ID+"-v1.md")
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("expected file at %s: %v", newPath, err)
	}
}

// 版本号格式不对时拒绝，不猜。
func TestUpdatePromptRejectsBadTag(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "坏版本号", Body: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "坏版本号", Body: "正文", Tag: "second",
	}); err == nil {
		t.Fatal("invalid tag should be rejected")
	}
}

// 覆盖不存在的版本要报错，不能悄悄新建。
func TestUpdatePromptRejectsMissingTag(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "缺版本", Body: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "缺版本", Body: "正文", Tag: "v9",
	}); err == nil {
		t.Fatal("missing tag should be rejected")
	}
}
