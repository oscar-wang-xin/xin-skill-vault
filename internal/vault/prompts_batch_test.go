package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/promptmd"
)

func newBatchService(t *testing.T) *Service {
	t.Helper()
	svc := NewService()
	if err := svc.startupAt(appdir.At(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.ServiceShutdown() })
	return svc
}

func seedBatchPrompts(t *testing.T, svc *Service) {
	t.Helper()
	root := svc.promptRoot()
	write := func(category, name, content string) {
		dir := filepath.Join(root, category)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("写作", "b1-v1.md", "---\nid: b1\ntitle: 条目一\ncategory: 写作\ntags: [甲, 乙]\nversion: 1\n---\n\n正文一\n")
	write("写作", "b2-v2.md", "---\nid: b2\ntitle: 条目二\ncategory: 写作\ntags: [甲]\nversion: 2\npinned: true\n---\n\n置顶正文二\n")
	write("代码", "b3-v1.md", "---\nid: b3\ntitle: 条目三\ncategory: 代码\nversion: 1\n---\n\n正文三\n")
	if _, err := svc.ListPrompts(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchUpdatePromptsCategoryAndTags(t *testing.T) {
	svc := newBatchService(t)
	seedBatchPrompts(t, svc)

	res, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{
		IDs:        []string{"b1", "b2"},
		Category:   "办公",
		AddTags:    []string{"丙"},
		RemoveTags: []string{"甲"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 2 || len(res.Failed) != 0 {
		t.Fatalf("result = %+v", res)
	}
	// 标签只增删指定项：b1 去掉甲、保留乙、新增丙；b2 去掉甲、新增丙。
	p1 := filepath.Join(svc.promptRoot(), "办公", "b1-v1.md")
	f1, err := promptmd.Parse(p1)
	if err != nil {
		t.Fatal(err)
	}
	if len(f1.Tags) != 2 || f1.Tags[0] != "乙" || f1.Tags[1] != "丙" {
		t.Fatalf("b1 tags = %v", f1.Tags)
	}
	p2 := filepath.Join(svc.promptRoot(), "办公", "b2-v2.md")
	f2, err := promptmd.Parse(p2)
	if err != nil {
		t.Fatal(err)
	}
	if !f2.Pinned || f2.Version != 2 || !strings.Contains(f2.Body, "置顶正文二") {
		t.Fatalf("b2 lost pinned/version/body: %+v", f2)
	}
	// 旧分类文件已移走。
	if _, err := os.Stat(filepath.Join(svc.promptRoot(), "写作", "b1-v1.md")); !os.IsNotExist(err) {
		t.Fatal("old b1 file still present")
	}
	// 未选中的条目原样不动。
	f3, err := promptmd.Parse(filepath.Join(svc.promptRoot(), "代码", "b3-v1.md"))
	if err != nil || f3.Category != "代码" {
		t.Fatalf("b3 was modified: %+v %v", f3, err)
	}
}

func TestBatchUpdatePromptsOnlyTags(t *testing.T) {
	svc := newBatchService(t)
	seedBatchPrompts(t, svc)
	res, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{
		IDs:     []string{"b3"},
		AddTags: []string{"新增"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 {
		t.Fatalf("result = %+v", res)
	}
	f, err := promptmd.Parse(filepath.Join(svc.promptRoot(), "代码", "b3-v1.md"))
	if err != nil || len(f.Tags) != 1 || f.Tags[0] != "新增" {
		t.Fatalf("tags = %v %v", f.Tags, err)
	}
}

func TestBatchUpdatePromptsReportsPerItemFailure(t *testing.T) {
	svc := newBatchService(t)
	seedBatchPrompts(t, svc)
	res, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{
		IDs:     []string{"b1", "missing", "b1"},
		AddTags: []string{"标签"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || len(res.Failed) != 1 || res.Failed["missing"] == "" {
		t.Fatalf("result = %+v", res)
	}
}

func TestBatchUpdatePromptsRejectsInvalidInput(t *testing.T) {
	svc := newBatchService(t)
	seedBatchPrompts(t, svc)
	if _, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{}); err == nil {
		t.Fatal("empty ids should fail")
	}
	if _, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{IDs: []string{"b1"}}); err == nil {
		t.Fatal("no changes should fail")
	}
	if _, err := svc.BatchUpdatePrompts(ipc.BatchUpdatePromptsRequest{
		IDs: []string{"b1"}, Category: "../escape",
	}); err == nil {
		t.Fatal("bad category should fail")
	}
}
