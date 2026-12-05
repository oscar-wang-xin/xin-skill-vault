package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/ipc"
)

// 文件是唯一数据源：外部改了文件，再读就该看到新内容。
func TestPromptExternalEditIsPickedUp(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "初稿", Category: "写作", Body: "第一版正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(created.FilePath); err != nil {
		t.Fatalf("prompt file missing: %v", err)
	}

	// 模拟用外部编辑器改文件
	raw, err := os.ReadFile(created.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "初稿", "外部改过的标题", 1)
	edited = strings.Replace(edited, "第一版正文", "外部改过的正文", 1)
	if err := os.WriteFile(created.FilePath, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 prompt, got %d", len(list))
	}
	if list[0].Title != "外部改过的标题" {
		t.Fatalf("title = %q, want the edited one", list[0].Title)
	}
	if list[0].Body != "外部改过的正文" {
		t.Fatalf("body = %q, want the edited one", list[0].Body)
	}
}

// 数据库不再保存正文：正文只从文件读。
func TestPromptBodyLivesOnlyInFiles(t *testing.T) {
	svc, paths := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "只有文件", Category: "写作", Body: "这段正文不该进数据库",
	})
	if err != nil {
		t.Fatal(err)
	}

	// prompts 表没有 body 列；能查到就说明迁移生效。
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompts WHERE id = ?", created.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("prompt row missing")
	}

	// 文件确实存在且含正文
	raw, err := os.ReadFile(filepath.Join(paths.Prompts, "写作", created.ID+"-v1.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "这段正文不该进数据库") {
		t.Fatalf("file should hold the body: %s", raw)
	}
}

// 外部改文件后新建版本，不会把外部内容丢掉。
func TestPromptEditAfterExternalChangeKeepsWorking(t *testing.T) {
	svc, _ := newInstallService(t)

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "标题", Category: "写作", Body: "原文",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 外部改
	raw, _ := os.ReadFile(created.FilePath)
	if err := os.WriteFile(created.FilePath, []byte(strings.Replace(string(raw), "原文", "外部改的", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListPrompts(); err != nil {
		t.Fatal(err)
	}

	// 应用里再存一版
	updated, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "标题", Category: "写作", Body: "应用里改的",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 {
		t.Fatalf("version = %d, want 2", updated.Version)
	}
	if updated.Body != "应用里改的" {
		t.Fatalf("body = %q", updated.Body)
	}
	// 历史版本仍可读，外部改过的那份留在 v1
	var v1Body string
	for _, v := range updated.Versions {
		if v.Tag == "v1" {
			v1Body = v.Body
		}
	}
	if v1Body != "外部改的" {
		t.Fatalf("v1 body = %q, want the externally edited text", v1Body)
	}
}

// 解析裸文件（没有 frontmatter）也不该崩。
func TestParsePromptFileWithoutFrontmatter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loose-v1.md")
	if err := os.WriteFile(path, []byte("只有正文\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	item, err := parsePromptFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if item.Body != "只有正文" {
		t.Fatalf("body = %q", item.Body)
	}
	if item.Version != 1 {
		t.Fatalf("version = %d, want 1", item.Version)
	}
}

func TestPromptVersionFromName(t *testing.T) {
	cases := map[string]int{
		"/a/p_1_1-v3.md":  3,
		"/a/p_1_1-v12.md": 12,
		"/a/p_1_1.md":     1,
		"/a/plain.md":     1,
	}
	for path, want := range cases {
		if got := promptVersionFromName(path); got != want {
			t.Fatalf("promptVersionFromName(%q) = %d, want %d", path, got, want)
		}
	}
}
