package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// 提示词 ID 会被拼成 <id>-vN.md，带路径的 ID 必须拦住：
// 否则一个被导入 .md 的 frontmatter 就能把文件写到提示词目录之外。
func TestImportPromptsRejectsTraversalID(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	// 待导入的目录里放一个 frontmatter id 带路径穿越的文件。
	source := filepath.Join(home, "incoming", "办公")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: ../../escaped\ntitle: 穿越\ncategory: 办公\nversion: 1\n---\n\n正文\n"
	if err := os.WriteFile(filepath.Join(source, "evil-v1.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	imported, err := svc.ImportPrompts(ipc.ImportPromptsRequest{Dir: filepath.Join(home, "incoming")})
	if err != nil {
		t.Fatal(err)
	}
	if imported.Imported != 1 {
		t.Fatalf("应以清洗后的 ID 导入成功：%+v", imported)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("导入后应有 1 条，得到 %+v", list)
	}
	if strings.ContainsAny(list[0].ID, `/\`) || strings.Contains(list[0].ID, "..") {
		t.Fatalf("导入后的 ID 仍带路径：%q", list[0].ID)
	}
	// 文件必须落在提示词根目录里。
	root := filepath.Clean(paths.Prompts)
	if !within(root, filepath.Clean(list[0].FilePath)) {
		t.Fatalf("导入的文件落到了提示词目录之外：%s", list[0].FilePath)
	}
	// 根目录外不应出现任何名字以 escaped 开头的文件。
	if escaped := filepath.Join(paths.AppDir, "escaped-v1.md"); pathExists(escaped) {
		t.Fatalf("文件被写到提示词目录之外：%s", escaped)
	}
}

// 落盘处（writePromptVersion）本身也要挡住非法 ID，任何调用路径都绕不过去。
func TestWritePromptVersionRejectsUnsafeID(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	for _, id := range []string{"../escape", "a/b", "a\\b", "x:y", ".hidden", "trail."} {
		if _, _, err := svc.writePromptVersion(id, 1, "t", "办公", nil, "body", "", ""); err == nil {
			t.Fatalf("writePromptVersion(%q) 应被拒绝", id)
		}
	}
	// 正常 ID 照常可写（含中文）。
	if _, _, err := svc.writePromptVersion("p_中文-1", 1, "t", "办公", nil, "body", "", ""); err != nil {
		t.Fatalf("正常 ID 应可写：%v", err)
	}
}

// 更新接口的入参 ID 也要过同一套校验。
func TestUpdatePromptRejectsUnsafeID(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	_, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{ID: "../evil", Title: "t", Body: "b"})
	if err == nil {
		t.Fatal("带路径的提示词 ID 应被拒绝")
	}
	if !strings.Contains(err.Error(), "ID") {
		t.Fatalf("错误应指向 ID 不合法：%v", err)
	}
}

func TestSafePromptID(t *testing.T) {
	valid := []string{"p_1", "p-2", "中文提示词", "a.b"}
	invalid := []string{"", ".", "..", "../x", `a\b`, "a/b", "a:b", "a*b", "a?b", `a"b`, "a<b", "a|b", ".hidden", "trail.", "line\nbreak"}
	for _, id := range valid {
		if !safePromptID(id) {
			t.Fatalf("safePromptID(%q) = false, want true", id)
		}
	}
	for _, id := range invalid {
		if safePromptID(id) {
			t.Fatalf("safePromptID(%q) = true, want false", id)
		}
	}
}
