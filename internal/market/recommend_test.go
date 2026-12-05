package market

import "testing"

func TestParseRecommend(t *testing.T) {
	body := []byte(`{
  "schemaVersion": 1,
  "version": "2026-12-01",
  "updatedAt": "2026-12-01T10:00:00Z",
  "title": "本期精选",
  "skills": [
    {"name": "Skill Vetter", "title": "技能安全审查", "summary": "检查权限与可疑命令",
     "reason": "安装第三方技能前先跑一遍", "tags": ["安全", "审查"],
     "url": "https://github.com/example/vetter", "updatedAt": "2026-11-30"},
    {"name": "   "},
    {"title": "前端设计规范", "summary": "排版与动效", "tags": ["设计"]}
  ]
}`)

	feed, err := ParseRecommend(body)
	if err != nil {
		t.Fatalf("ParseRecommend() error = %v", err)
	}
	if feed.Version != "2026-12-01" || feed.Title != "本期精选" {
		t.Fatalf("feed meta = %+v", feed)
	}
	if len(feed.Skills) != 2 {
		t.Fatalf("skills = %d, want 2 (blank entry dropped)", len(feed.Skills))
	}
	first := feed.Skills[0]
	if first.DisplayName() != "技能安全审查" {
		t.Fatalf("display name = %q", first.DisplayName())
	}
	if first.ID == "" {
		t.Fatal("expected generated id")
	}
	if len(first.Tags) != 2 || first.Updated != "2026-11-30" {
		t.Fatalf("first = %+v", first)
	}
	if feed.Skills[1].DisplayName() != "前端设计规范" {
		t.Fatalf("second display name = %q", feed.Skills[1].DisplayName())
	}
}

func TestParseRecommendRejectsNewerSchema(t *testing.T) {
	if _, err := ParseRecommend([]byte(`{"schemaVersion": 9, "skills": []}`)); err == nil {
		t.Fatal("expected newer schema to be rejected")
	}
}

func TestParseRecommendRejectsBrokenJSON(t *testing.T) {
	if _, err := ParseRecommend([]byte(`{not json`)); err == nil {
		t.Fatal("expected broken json to fail")
	}
}

func TestFetchRecommendRequiresHTTP(t *testing.T) {
	if _, err := FetchRecommend(t.Context(), "file:///etc/passwd"); err == nil {
		t.Fatal("expected non-http URL to be rejected")
	}
}

func TestRecommendSlug(t *testing.T) {
	if got := recommendSlug("Skill Vetter!"); got != "skill-vetter" {
		t.Fatalf("slug = %q", got)
	}
	if got := recommendSlug("技能安全审查"); got != "技能安全审查" {
		t.Fatalf("slug for chinese = %q", got)
	}
}
