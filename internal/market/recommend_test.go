package market

import (
	"strings"
	"testing"
)

// 线上清单用的是 snake_case，字段名与早期 camelCase 不同，必须能正确读入。
const liveFeedSample = `{
  "schema_version": "1.0",
  "updated_at": "2026-12-05",
  "skills": [
    {
      "name": "answer-me-with-html",
      "category": "设计与UI",
      "version": "v0.6.4",
      "update_date": "2026-11-24",
      "download_url": "https://github.com/QingYunA/answer-me-with-html",
      "repo": "QingYunA/answer-me-with-html",
      "author": "QingYunA",
      "description": "Answer me with HTML.",
      "stars": 6832,
      "downloads": "",
      "note": "把 AI 回答渲染成一页可交互 HTML。",
      "created_date": "2026-12-05",
      "install_url": "https://github.com/QingYunA/answer-me-with-html",
      "source": "github-api",
      "fetched_at": "2026-12-05T17:59:08+08:00"
    },
    {
      "name": "xin-ideas",
      "category": "效率",
      "version": "v1.1.0",
      "update_date": "2026-09-22",
      "repo": "oscar-wang-xin/xin-ideas",
      "author": "oscar-wang-xin",
      "stars": 3,
      "downloads": 0
    }
  ]
}`

func TestParseRecommendLiveFeed(t *testing.T) {
	feed, err := ParseRecommend([]byte(liveFeedSample))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if feed.SchemaVersion != 1 {
		t.Fatalf("schema = %d, want 1", feed.SchemaVersion)
	}
	if feed.UpdatedAt != "2026-12-05" {
		t.Fatalf("updated_at = %q", feed.UpdatedAt)
	}
	if len(feed.Skills) != 2 {
		t.Fatalf("skills = %d, want 2", len(feed.Skills))
	}

	first := feed.Skills[0]
	if first.Name != "answer-me-with-html" {
		t.Fatalf("name = %q", first.Name)
	}
	if first.Category != "设计与UI" {
		t.Fatalf("category = %q", first.Category)
	}
	if first.Version != "v0.6.4" {
		t.Fatalf("version = %q", first.Version)
	}
	if first.Stars != 6832 {
		t.Fatalf("stars = %d", first.Stars)
	}
	if first.Repo != "QingYunA/answer-me-with-html" {
		t.Fatalf("repo = %q", first.Repo)
	}
	if first.Note == "" {
		t.Fatal("note should be kept")
	}
	if first.ID == "" || strings.Contains(first.ID, "/") {
		t.Fatalf("id = %q, want a slug", first.ID)
	}
	if got := first.InstallSource(); got != "https://github.com/QingYunA/answer-me-with-html" {
		t.Fatalf("install source = %q", got)
	}
}

// install_url 缺失时回退到 repo 拼出的 GitHub 地址。
func TestInstallSourceFallsBackToRepo(t *testing.T) {
	feed, err := ParseRecommend([]byte(liveFeedSample))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if got := feed.Skills[1].InstallSource(); got != "https://github.com/oscar-wang-xin/xin-ideas" {
		t.Fatalf("install source = %q", got)
	}
}

// downloads 在清单里可能是空串，不能因此丢掉整条。
func TestDownloadCountHandlesEmpty(t *testing.T) {
	cases := []struct {
		in   RecommendSkill
		want int
	}{
		{RecommendSkill{Downloads: ""}, 0},
		{RecommendSkill{Downloads: nil}, 0},
		{RecommendSkill{Downloads: float64(1200)}, 1200},
		{RecommendSkill{Downloads: "340"}, 340},
	}
	for _, tc := range cases {
		if got := tc.in.DownloadCount(); got != tc.want {
			t.Fatalf("DownloadCount(%#v) = %d, want %d", tc.in.Downloads, got, tc.want)
		}
	}
}

// 没有 name 也没有 title 的条目直接丢弃。
func TestParseRecommendDropsNamelessEntries(t *testing.T) {
	body := `{"schema_version":"1.0","skills":[
		{"name":"","title":"","repo":"a/b"},
		{"name":"kept","repo":"a/c"}
	]}`
	feed, err := ParseRecommend([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(feed.Skills) != 1 || feed.Skills[0].Name != "kept" {
		t.Fatalf("unexpected skills: %+v", feed.Skills)
	}
}

// 同一 repo 重复出现只保留一条。
func TestParseRecommendDeduplicatesByRepo(t *testing.T) {
	body := `{"schema_version":"1.0","skills":[
		{"name":"a","repo":"owner/repo"},
		{"name":"a","repo":"owner/repo"}
	]}`
	feed, err := ParseRecommend([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(feed.Skills) != 1 {
		t.Fatalf("skills = %d, want 1", len(feed.Skills))
	}
}

// 版本号高于当前支持版本时明确报错，而不是静默降级。
func TestParseRecommendRejectsNewerSchema(t *testing.T) {
	body := `{"schema_version":"99","skills":[]}`
	if _, err := ParseRecommend([]byte(body)); err == nil {
		t.Fatal("expected an error for a newer schema version")
	}
}

// 仍然接受早期的 camelCase 与整数版本号写法。
func TestParseRecommendAcceptsLegacyShape(t *testing.T) {
	body := `{"schemaVersion":1,"updatedAt":"2026-01-01","skills":[{"name":"old","title":"Old","reason":"因为"}]}`
	feed, err := ParseRecommend([]byte(body))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if feed.UpdatedAt != "2026-01-01" {
		t.Fatalf("updated = %q", feed.UpdatedAt)
	}
	if len(feed.Skills) != 1 || feed.Skills[0].Reason != "因为" {
		t.Fatalf("unexpected: %+v", feed.Skills)
	}
}
