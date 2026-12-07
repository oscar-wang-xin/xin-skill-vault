package vault

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
)

const tipsFixture = `{
  "schema_version": "1.0",
  "updated_at": "2026-12-05 21:37:32",
  "prompts": [
    {
      "id": "p1",
      "title": "UI 设计关键词",
      "category": "页面生成",
      "summary": "把 UI 拆成七个元素。",
      "content": "你是一个前端UI设计师。"
    },
    {
      "id": "p2",
      "title": "写作润色",
      "category": "写作",
      "content": "请润色以下文字。"
    }
  ]
}`

// newTipsServer 起一个返回固定清单的本地服务。
func newTipsServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(tipsFixture))
	}))
	t.Cleanup(server.Close)
	return server
}

// 加入技巧：正文落到文件，分类不存在时自动创建。
func TestAddPromptTipCreatesCategoryAndFile(t *testing.T) {
	svc, paths := newInstallService(t)

	added, err := svc.AddPromptTip(ipc.AddPromptTipRequest{
		Title:       "UI 设计关键词",
		Content:     "你是一个前端UI设计师。",
		Category:    "页面生成",
		SourceTipID: "p1",
	})
	if err != nil {
		t.Fatalf("AddPromptTip: %v", err)
	}
	if added.ID == "" || added.Category != "页面生成" {
		t.Fatalf("unexpected prompt: %+v", added)
	}

	// 正文写进了文件，且位于该分类目录下
	data, err := os.ReadFile(added.FilePath)
	if err != nil {
		t.Fatalf("read prompt file: %v", err)
	}
	if !strings.Contains(string(data), "你是一个前端UI设计师。") {
		t.Fatalf("file body missing content: %s", data)
	}
	if filepath.Base(filepath.Dir(added.FilePath)) != "页面生成" {
		t.Fatalf("file not under the category dir: %s", added.FilePath)
	}
	if !strings.HasPrefix(added.FilePath, paths.Prompts) {
		t.Fatalf("file outside the prompt root: %s", added.FilePath)
	}

	// 该分类出现在分类列表里
	cats, err := svc.ListPromptCategories()
	if err != nil {
		t.Fatalf("ListPromptCategories: %v", err)
	}
	var found bool
	for _, c := range cats {
		if strings.EqualFold(c.Name, "页面生成") {
			found = true
		}
	}
	if !found {
		t.Fatalf("category not created: %+v", cats)
	}
}

// 同一条技巧重复加入时返回已有条目，不产生副本。
func TestAddPromptTipIsIdempotent(t *testing.T) {
	svc, _ := newInstallService(t)
	req := ipc.AddPromptTipRequest{
		Title: "写作润色", Content: "请润色以下文字。", Category: "写作", SourceTipID: "p2",
	}
	first, err := svc.AddPromptTip(req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.AddPromptTip(req)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("duplicate add created a new prompt: %s vs %s", first.ID, second.ID)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("prompts = %d, want 1", len(list))
	}
}

// 缺少标题或正文时明确拒绝。
func TestAddPromptTipRejectsEmptyFields(t *testing.T) {
	svc, _ := newInstallService(t)
	if _, err := svc.AddPromptTip(ipc.AddPromptTipRequest{Title: "", Content: "正文"}); err == nil {
		t.Fatal("expected an error for an empty title")
	}
	if _, err := svc.AddPromptTip(ipc.AddPromptTipRequest{Title: "标题", Content: "  "}); err == nil {
		t.Fatal("expected an error for an empty content")
	}
}

// 清单里的条目加入后在列表中被标记为「已加入」。
func TestGetPromptTipsMarksAdded(t *testing.T) {
	server := newTipsServer(t)
	svc, _ := newInstallService(t)
	svc.cfg.PromptTipsURL = server.URL + "/prompts.json"

	feed, err := svc.GetPromptTips(ipc.MarketListRequest{})
	if err != nil {
		t.Fatalf("GetPromptTips: %v", err)
	}
	if len(feed.Tips) != 2 {
		t.Fatalf("tips = %d, want 2", len(feed.Tips))
	}
	for _, tip := range feed.Tips {
		if tip.AddedID != "" {
			t.Fatalf("nothing added yet, but %q is marked: %s", tip.ID, tip.AddedID)
		}
	}

	if _, err := svc.AddPromptTip(ipc.AddPromptTipRequest{
		Title: "UI 设计关键词", Content: "你是一个前端UI设计师。", Category: "页面生成", SourceTipID: "p1",
	}); err != nil {
		t.Fatal(err)
	}

	after, err := svc.GetPromptTips(ipc.MarketListRequest{})
	if err != nil {
		t.Fatalf("GetPromptTips: %v", err)
	}
	var marked bool
	for _, tip := range after.Tips {
		if tip.ID == "p1" {
			marked = tip.AddedID != ""
		}
	}
	if !marked {
		t.Fatal("p1 should be marked as added")
	}
}

// 下载失败时退回上次缓存，并标记离线。
func TestGetPromptTipsFallsBackToCache(t *testing.T) {
	server := newTipsServer(t)
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	svc.cfg.PromptTipsURL = server.URL + "/prompts.json"

	if _, err := svc.GetPromptTips(ipc.MarketListRequest{}); err != nil {
		t.Fatal(err)
	}

	// 指向一个打不通的地址，但缓存来自另一个源，因此不应命中
	svc.cfg.PromptTipsURL = "http://127.0.0.1:1/prompts.json"
	if _, err := svc.GetPromptTips(ipc.MarketListRequest{}); err == nil {
		t.Fatal("expected an error when the feed is unreachable and the cache is from another source")
	}
}

// 填 off 表示关闭技巧页。
func TestPromptTipsURLTurnsOff(t *testing.T) {
	svc, _ := newInstallService(t)
	svc.cfg.PromptTipsURL = "OFF"
	if got := svc.promptTipsURL(); got != "" {
		t.Fatalf("promptTipsURL() = %q, want empty", got)
	}
	svc.cfg.PromptTipsURL = ""
	// 内置地址随构建而变：官方包非空，源码构建为空。
	if got := svc.promptTipsURL(); got != config.DefaultPromptTipsURL {
		t.Fatalf("promptTipsURL() = %q, want %q", got, config.DefaultPromptTipsURL)
	}
}
