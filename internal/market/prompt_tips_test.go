package market

import (
	"strings"
	"testing"
)

// 线上技巧清单的字段形态。
const liveTipsSample = `{
  "schema_version": "1.0",
  "updated_at": "2026-12-05 21:37:32",
  "prompts": [
    {
      "id": "p20261205213237_6cfdcd",
      "title": "AI 自动生成 UI 设计关键词 Prompt",
      "category": "页面生成",
      "summary": "把 UI 设计拆成七个元素。",
      "content": "你是一个前端UI设计师。",
      "source": "manual",
      "preview": "",
      "created_at": "2026-12-05"
    },
    {
      "id": "p2",
      "title": "写作润色",
      "category": "写作",
      "content": "请润色以下文字。"
    }
  ]
}`

func TestParsePromptTipsLiveFeed(t *testing.T) {
	feed, err := ParsePromptTips([]byte(liveTipsSample))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if feed.SchemaVersion != 1 {
		t.Fatalf("schema = %d", feed.SchemaVersion)
	}
	if feed.UpdatedAt != "2026-12-05 21:37:32" {
		t.Fatalf("updated = %q", feed.UpdatedAt)
	}
	if len(feed.Tips) != 2 {
		t.Fatalf("tips = %d, want 2", len(feed.Tips))
	}
	first := feed.Tips[0]
	if first.ID != "p20261205213237_6cfdcd" || first.Category != "页面生成" {
		t.Fatalf("first tip = %+v", first)
	}
	if first.Content == "" || first.Summary == "" {
		t.Fatal("content and summary should be kept")
	}
}

// 缺标题或正文的条目没有加入价值，直接丢弃。
func TestParsePromptTipsDropsIncompleteEntries(t *testing.T) {
	body := `{"prompts":[
		{"id":"a","title":"","content":"有正文"},
		{"id":"b","title":"有标题","content":""},
		{"id":"c","title":"完整","content":"正文"}
	]}`
	feed, err := ParsePromptTips([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(feed.Tips) != 1 || feed.Tips[0].ID != "c" {
		t.Fatalf("unexpected tips: %+v", feed.Tips)
	}
}

// id 重复时只保留第一条。
func TestParsePromptTipsDeduplicatesByID(t *testing.T) {
	body := `{"prompts":[
		{"id":"same","title":"甲","content":"正文一"},
		{"id":"same","title":"乙","content":"正文二"}
	]}`
	feed, err := ParsePromptTips([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(feed.Tips) != 1 || feed.Tips[0].Title != "甲" {
		t.Fatalf("unexpected tips: %+v", feed.Tips)
	}
}

// 没写 id 的条目用标题生成 slug，保证前端能稳定做键。
func TestParsePromptTipsGeneratesMissingID(t *testing.T) {
	body := `{"prompts":[{"title":"写作 润色","content":"正文"}]}`
	feed, err := ParsePromptTips([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(feed.Tips) != 1 || feed.Tips[0].ID == "" {
		t.Fatalf("expected a generated id, got %+v", feed.Tips)
	}
	if strings.Contains(feed.Tips[0].ID, " ") {
		t.Fatalf("id should be a slug, got %q", feed.Tips[0].ID)
	}
}

// 版本号高于当前支持版本时明确报错。
func TestParsePromptTipsRejectsNewerSchema(t *testing.T) {
	if _, err := ParsePromptTips([]byte(`{"schema_version":"99","prompts":[]}`)); err == nil {
		t.Fatal("expected an error for a newer schema version")
	}
}

// 仍接受 camelCase 与数值版本号。
func TestParsePromptTipsAcceptsLegacyShape(t *testing.T) {
	body := `{"schemaVersion":1,"updatedAt":"2026-01-01","prompts":[{"title":"旧格式","content":"正文"}]}`
	feed, err := ParsePromptTips([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if feed.UpdatedAt != "2026-01-01" || len(feed.Tips) != 1 {
		t.Fatalf("unexpected feed: %+v", feed)
	}
}
