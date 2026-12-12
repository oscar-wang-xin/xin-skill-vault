package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// 导出再导入应还原全部版本与置顶标记。
func TestExportImportPromptsRoundTrip(t *testing.T) {
	// 源库：一个两版、置顶旧版本的提示词。
	homeA := t.TempDir()
	pathsA := appdir.At(homeA)
	svcA := NewService()
	if err := svcA.startupAt(pathsA); err != nil {
		t.Fatal(err)
	}
	created, err := svcA.CreatePrompt(ipc.CreatePromptRequest{Title: "周报", Category: "办公", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcA.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "周报", Category: "办公", Body: "第二版", NewVersion: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svcA.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	exported, err := svcA.ExportPrompts(ipc.ExportPromptsRequest{Dir: outDir})
	if err != nil {
		t.Fatal(err)
	}
	if exported.Count != 2 {
		t.Fatalf("应导出 2 个版本文件，得到 %d", exported.Count)
	}
	svcA.ServiceShutdown()

	// 目标库：空提示词目录，导入刚才那批。
	homeB := t.TempDir()
	pathsB := appdir.At(homeB)
	svcB := NewService()
	if err := svcB.startupAt(pathsB); err != nil {
		t.Fatal(err)
	}
	defer svcB.ServiceShutdown()
	imported, err := svcB.ImportPrompts(ipc.ImportPromptsRequest{Dir: exported.Path})
	if err != nil {
		t.Fatal(err)
	}
	if imported.Imported != 2 || len(imported.Failed) != 0 {
		t.Fatalf("导入结果不对：%+v", imported)
	}

	list, err := svcB.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].Versions) != 2 {
		t.Fatalf("导入后应有 1 条 2 版，得到 %+v", list)
	}
	if !list[0].Versions[0].Pinned || list[0].Versions[0].Tag != "v1" {
		t.Fatalf("置顶标记应保留：%+v", list[0].Versions)
	}
	if list[0].Category != "办公" {
		t.Fatalf("分类应保留，得到 %q", list[0].Category)
	}

	// 再导一次同样的目录：内容相同，应全部跳过。
	again, err := svcB.ImportPrompts(ipc.ImportPromptsRequest{Dir: exported.Path})
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.Skipped != 2 {
		t.Fatalf("重复导入应全部跳过，得到 %+v", again)
	}
}

// ID 冲突时换新 ID，不覆盖原有内容。
func TestImportPromptsRenamesClashingID(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "原有", Category: "测试", Body: "原有正文"})
	if err != nil {
		t.Fatal(err)
	}
	// 造一个同 ID、但内容不同的导入目录。
	importDir := filepath.Join(home, "incoming", "测试")
	if err := os.MkdirAll(importDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: " + created.ID + "\ntitle: 外来\ncategory: 测试\nversion: 1\n---\n\n外来正文\n"
	file := filepath.Join(importDir, created.ID+"-v1.md")
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := svc.ImportPrompts(ipc.ImportPromptsRequest{Dir: filepath.Join(home, "incoming")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Renamed != 1 {
		t.Fatalf("应新增 1 条并换 ID：%+v", res)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("原条目应保留，共 2 条，得到 %d", len(list))
	}
	for _, p := range list {
		if p.ID == created.ID && p.Title != "原有" {
			t.Fatalf("原条目被覆盖了：%+v", p)
		}
	}
}
