package xinhelper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePromptFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPromptsTakesLatestVersionAndSortsPinnedFirst(t *testing.T) {
	root := t.TempDir()
	writePromptFile(t, root, "开发/p_1-v1.md", "---\nid: p_1\ntitle: 旧标题\ncategory: 开发\nversion: 1\n---\n\n旧正文\n")
	writePromptFile(t, root, "开发/p_1-v2.md", "---\nid: p_1\ntitle: 新标题\ncategory: 开发\ntags:\n    - 开发\nversion: 2\npinned: true\n---\n\n新正文\n")
	writePromptFile(t, root, "未分类/p_2-v1.md", "---\nid: p_2\ntitle: 周报模板\ncategory: 未分类\nversion: 1\n---\n\n周报正文\n")

	pins := map[string]string{"p_1": "2026-12-20T10:00:00.000000000Z"}
	got, err := LoadPrompts(root, pins)
	if err != nil {
		t.Fatalf("LoadPrompts: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("同一 id 应只留一份，得到 %d 条：%+v", len(got), got)
	}
	if got[0].ID != "p_1" || got[0].Title != "新标题" || got[0].Version != 2 || !got[0].Pinned {
		t.Errorf("置顶的最新版应排第一：%+v", got[0])
	}
	if got[0].PinnedAt != pins["p_1"] {
		t.Errorf("置顶时间应来自 pins：%q", got[0].PinnedAt)
	}
	if got[0].Body != "新正文" {
		t.Errorf("正文应为最新版：%q", got[0].Body)
	}
	if got[1].ID != "p_2" || got[1].Pinned {
		t.Errorf("第二条应为 p_2：%+v", got[1])
	}
}

func TestLoadPromptsFallsBackWhenFrontmatterMissing(t *testing.T) {
	root := t.TempDir()
	writePromptFile(t, root, "项目/随便起的名字.md", "只有正文没有 frontmatter")
	got, err := LoadPrompts(root, nil)
	if err != nil {
		t.Fatalf("LoadPrompts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("应读出 1 条，得到 %d", len(got))
	}
	p := got[0]
	if p.ID != "随便起的名字" || p.Category != "项目" || p.Version != 1 {
		t.Errorf("缺 frontmatter 时应从文件名/目录名兜底：%+v", p)
	}
	if p.Body != "只有正文没有 frontmatter" {
		t.Errorf("body 应取全文：%q", p.Body)
	}
}

func TestLoadPromptsMissingRootReturnsEmpty(t *testing.T) {
	got, err := LoadPrompts(filepath.Join(t.TempDir(), "not-there"), nil)
	if err != nil {
		t.Fatalf("目录不存在不应报错：%v", err)
	}
	if len(got) != 0 {
		t.Errorf("目录不存在应返回空列表，得到 %d 条", len(got))
	}
}

func TestSavePromptWritesFileThatLoadPromptsCanRead(t *testing.T) {
	root := t.TempDir()
	saved, err := SavePrompt(root, SavePromptInput{
		Title:    "  周报三段式 ",
		Category: "项目",
		Tags:     []string{"周报"},
		Body:     "第一行\n第二行",
	})
	if err != nil {
		t.Fatalf("SavePrompt: %v", err)
	}
	if saved.ID == "" || saved.Version != 1 || saved.Title != "周报三段式" {
		t.Errorf("返回的 Prompt 不对：%+v", saved)
	}

	path := filepath.Join(root, "项目", saved.ID+"-v1.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("应写到 <root>/<分类>/<id>-v1.md：%v", err)
	}
	text := string(raw)
	if !strings.HasPrefix(text, "---\n") || !strings.Contains(text, "\nversion: 1\n") {
		t.Errorf("frontmatter 格式不对：%q", text[:min(len(text), 200)])
	}

	list, err := LoadPrompts(root, nil)
	if err != nil {
		t.Fatalf("LoadPrompts: %v", err)
	}
	if len(list) != 1 || list[0].ID != saved.ID || list[0].Body != "第一行\n第二行" || list[0].Category != "项目" {
		t.Errorf("LoadPrompts 读回不对：%+v", list)
	}
}

func TestSavePromptRejectsEmptyFieldsAndUnsafeCategory(t *testing.T) {
	root := t.TempDir()
	if _, err := SavePrompt(root, SavePromptInput{Title: " ", Body: "x"}); err == nil {
		t.Error("空标题应报错")
	}
	if _, err := SavePrompt(root, SavePromptInput{Title: "x", Body: " "}); err == nil {
		t.Error("空正文应报错")
	}
	if _, err := SavePrompt(root, SavePromptInput{Title: "x", Body: "y", Category: "a/../b"}); err == nil {
		t.Error("含 .. 的分类应报错")
	}
}

func TestLoadPromptsPinnedOrderByTimeDesc(t *testing.T) {
	root := t.TempDir()
	writePromptFile(t, root, "未分类/p_a-v1.md", "---\nid: p_a\ntitle: A\ncategory: 未分类\nversion: 1\n---\n\nA\n")
	writePromptFile(t, root, "未分类/p_b-v1.md", "---\nid: p_b\ntitle: B\ncategory: 未分类\nversion: 1\n---\n\nB\n")
	writePromptFile(t, root, "未分类/p_c-v1.md", "---\nid: p_c\ntitle: C\ncategory: 未分类\nversion: 1\n---\n\nC\n")
	pins := map[string]string{
		"p_a": "2026-12-20T10:00:00.000000000Z",
		"p_b": "2026-12-20T11:00:00.000000000Z",
	}
	got, err := LoadPrompts(root, pins)
	if err != nil {
		t.Fatalf("LoadPrompts: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("应读出 3 条，得到 %d", len(got))
	}
	// 两条置顶：后置顶的 p_b 在最上，p_a 次之，没置顶的 p_c 最后
	if got[0].ID != "p_b" || got[1].ID != "p_a" || got[2].ID != "p_c" || got[2].Pinned {
		t.Errorf("置顶排序不对：%s, %s, %s", got[0].ID, got[1].ID, got[2].ID)
	}
}

// 同一个 id 的多份版本里，frontmatter pinned: true 的那份才是「提示词管理里置顶的版本」：
// 浮窗列表的 tooltip 和插入都用它的内容，而不是版本号最高的那份。
func TestLoadPromptsPrefersVersionPinnedOlderVersion(t *testing.T) {
	root := t.TempDir()
	writePromptFile(t, root, "开发/p_9-v1.md", "---\nid: p_9\ntitle: 置顶版\ncategory: 开发\nversion: 1\npinned: true\n---\n\n置顶正文\n")
	writePromptFile(t, root, "开发/p_9-v2.md", "---\nid: p_9\ntitle: 草稿版\ncategory: 开发\nversion: 2\n---\n\n草稿正文\n")

	got, err := LoadPrompts(root, nil)
	if err != nil {
		t.Fatalf("LoadPrompts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("同一 id 应只留一份，得到 %d 条：%+v", len(got), got)
	}
	p := got[0]
	if p.Version != 1 || p.Body != "置顶正文" || !p.VersionPinned {
		t.Errorf("应取版本置顶的 v1：%+v", p)
	}
	if p.Pinned {
		t.Error("卡片置顶来自 pins，这里没传，不该是 true")
	}
}
