package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/ipc"
)

// makeVersionedPrompt 造一个有三版的提示词，返回它。
func makeVersionedPrompt(t *testing.T, svc *Service) ipc.PromptDTO {
	t.Helper()
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "置顶测试", Category: "测试", Body: "第一版",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"第二版", "第三版"} {
		if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
			ID: created.ID, Title: "置顶测试", Category: "测试", Body: body, NewVersion: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return created
}

// 置顶旧版本后：它排最前，并且成为卡片展示内容。
func TestPinPromptVersionPromotesVersion(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	pinned, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if !pinned.Versions[0].Pinned || pinned.Versions[0].Tag != "v1" {
		t.Fatalf("pinned version should be first: %+v", pinned.Versions)
	}
	if pinned.Body != "第一版" {
		t.Fatalf("display body = %q, want 第一版", pinned.Body)
	}
	// 版本号递增仍按最大版本走，不能因为置顶 v1 就退回 2。
	if pinned.Version != 3 {
		t.Fatalf("prompt version = %d, want 3", pinned.Version)
	}
}

// 置顶新版本时旧的自动取消。
func TestPinPromptVersionMovesPin(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	after, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v2", Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	pinnedTags := []string{}
	for _, v := range after.Versions {
		if v.Pinned {
			pinnedTags = append(pinnedTags, v.Tag)
		}
	}
	if len(pinnedTags) != 1 || pinnedTags[0] != "v2" {
		t.Fatalf("only v2 should stay pinned, got %v", pinnedTags)
	}
	if after.Versions[0].Tag != "v2" {
		t.Fatalf("v2 should be first, got %s", after.Versions[0].Tag)
	}
}

// 取消置顶后版本回到版本号顺序（这里 v3 本就最大，因此仍排第一）。
func TestUnpinRestoresVersionOrder(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: false})
	if err != nil {
		t.Fatal(err)
	}
	tags := make([]string, 0, len(restored.Versions))
	for _, v := range restored.Versions {
		tags = append(tags, v.Tag)
		if v.Pinned {
			t.Fatalf("no version should stay pinned: %+v", restored.Versions)
		}
	}
	if strings.Join(tags, ",") != "v3,v2,v1" {
		t.Fatalf("order = %v, want v3,v2,v1", tags)
	}
	if restored.Body != "第三版" {
		t.Fatalf("display body = %q, want 第三版", restored.Body)
	}
}

// 置顶状态写在文件 frontmatter 里，是唯一数据源。
func TestPinPromptVersionPersistsToFile(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v2", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(svc.promptRoot(), "测试", created.ID+"-v2.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "pinned: true") {
		t.Fatalf("file should record pinned:\n%s", raw)
	}
	// 正文不能被写坏。
	if !strings.Contains(string(raw), "第二版") {
		t.Fatalf("body missing in file:\n%s", raw)
	}
}

// 覆盖保存某个版本时，不能把它的置顶状态抹掉。
func TestOverwriteKeepsPin(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "置顶测试", Category: "测试", Body: "第一版改稿", Tag: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	var v1 ipc.PromptVersionDTO
	for _, v := range saved.Versions {
		if v.Tag == "v1" {
			v1 = v
		}
	}
	if !v1.Pinned {
		t.Fatalf("overwrite should keep pin: %+v", saved.Versions)
	}
	if !strings.Contains(v1.Body, "第一版改稿") {
		t.Fatalf("v1 body = %q", v1.Body)
	}
	if saved.Versions[0].Tag != "v1" {
		t.Fatalf("pinned v1 should stay first, got %s", saved.Versions[0].Tag)
	}
}

// 置顶后新建版本，版本号必须继续往上走，不能与已有版本撞号。
func TestNewVersionAfterPinDoesNotCollide(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "置顶测试", Category: "测试", Body: "第四版", NewVersion: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	tags := map[string]bool{}
	for _, v := range saved.Versions {
		if tags[v.Tag] {
			t.Fatalf("duplicate version tag %s", v.Tag)
		}
		tags[v.Tag] = true
	}
	if !tags["v4"] {
		t.Fatalf("expected v4, got %v", tags)
	}
	// 新版本不是置顶，所以 v1 仍排最前、仍是展示内容。
	if saved.Versions[0].Tag != "v1" {
		t.Fatalf("pinned v1 should stay first, got %s", saved.Versions[0].Tag)
	}
}
