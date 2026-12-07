package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 旧域名的清单地址在读取时迁到新域名，否则界面会一直显示过期清单。
func TestLoadMigratesLegacyFeedURLs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := []byte(`{
		"version": 1,
		"recommendUrl": "https://` + legacyFeedHost + `/app/feeds/recommend.json",
		"promptTipsUrl": "https://` + legacyFeedHost + `/app/feeds/tips.json"
	}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path, "/tmp/prompts")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RecommendURL != DefaultRecommendURL {
		t.Fatalf("recommendUrl = %q, want %q", cfg.RecommendURL, DefaultRecommendURL)
	}
	if cfg.PromptTipsURL != DefaultPromptTipsURL {
		t.Fatalf("promptTipsUrl = %q, want %q", cfg.PromptTipsURL, DefaultPromptTipsURL)
	}

	// 迁移结果要写回磁盘，否则每次启动都得重新迁一遍，设置页也会显示旧地址。
	again, err := Load(path, "/tmp/prompts")
	if err != nil {
		t.Fatal(err)
	}
	if again.RecommendURL != DefaultRecommendURL || again.PromptTipsURL != DefaultPromptTipsURL {
		t.Fatalf("migration was not persisted: %+v", again)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), legacyFeedHost) {
		t.Fatalf("legacy host still on disk: %s", raw)
	}
}

// 用户自己填的地址不能被迁移动到。
func TestLoadKeepsCustomFeedURL(t *testing.T) {
	const custom = "https://example.com/my-feed.json"
	cfg := Config{RecommendURL: custom, PromptTipsURL: custom}
	if got := migrateFeedURL(cfg.RecommendURL, DefaultRecommendURL); got != custom {
		t.Fatalf("custom url was rewritten to %q", got)
	}
	if got := migrateFeedURL(cfg.PromptTipsURL, DefaultPromptTipsURL); got != custom {
		t.Fatalf("custom url was rewritten to %q", got)
	}
}

// 空值保持为空，交给下游回落到内置地址。
func TestMigrateFeedURLKeepsEmpty(t *testing.T) {
	if got := migrateFeedURL("", DefaultRecommendURL); got != "" {
		t.Fatalf("empty url became %q", got)
	}
}

// 旧域名下的任何文件都不再可用，统一回落到当前构建的默认地址。
func TestMigrateFeedURLDropsLegacyFiles(t *testing.T) {
	legacy := "https://" + legacyFeedHost + "/app/feeds/removed.json"
	if got := migrateFeedURL(legacy, DefaultRecommendURL); got != DefaultRecommendURL {
		t.Fatalf("legacy url became %q, want %q", got, DefaultRecommendURL)
	}
}
