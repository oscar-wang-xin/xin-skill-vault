package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestPromptCategoryCRUD(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	list, err := svc.CreatePromptCategory("设计")
	if err != nil || len(list) != 1 || list[0].Name != "设计" {
		t.Fatalf("create category = %+v, err = %v", list, err)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "设计")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "按钮文案", Category: "设计", Body: "写一个按钮文案"}); err != nil {
		t.Fatal(err)
	}
	list, err = svc.RenamePromptCategory(ipc.PromptCategoryRequest{Name: "设计", NewName: "界面"})
	if err != nil || len(list) != 1 || list[0].Name != "界面" || list[0].Count != 1 {
		t.Fatalf("rename category = %+v, err = %v", list, err)
	}
	prompts, err := svc.ListPrompts()
	if err != nil || len(prompts) != 1 || prompts[0].Category != "界面" {
		t.Fatalf("prompt after rename = %+v, err = %v", prompts, err)
	}
	if _, err := svc.DeletePromptCategory("界面"); err == nil {
		t.Fatal("expected non-empty category delete to fail")
	}
	if _, err := svc.CreatePromptCategory("空分类"); err != nil {
		t.Fatal(err)
	}
	list, err = svc.DeletePromptCategory("空分类")
	if err != nil || len(list) != 1 {
		t.Fatalf("delete empty category = %+v, err = %v", list, err)
	}
}
