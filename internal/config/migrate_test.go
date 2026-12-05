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
		"recommendUrl": "https://app.zhi-wo.com/app/xin-skill-vault-new/xin_skill_collect.json",
		"promptTipsUrl": "https://app.zhi-wo.com/app/xin-skill-vault-new/xin_prompt_list.json"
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
	if strings.Contains(string(raw), "app.zhi-wo.com") {
		t.Fatalf("legacy host still on disk: %s", raw)
	}
}

// 用户自己填的地址不能被迁移动到。
func TestLoadKeepsCustomFeedURL(t *testing.T) {
	const custom = "https://example.com/my-feed.json"
	cfg := Config{RecommendURL: custom, PromptTipsURL: custom}
	if got := migrateFeedURL(cfg.RecommendURL); got != custom {
		t.Fatalf("custom url was rewritten to %q", got)
	}
	if got := migrateFeedURL(cfg.PromptTipsURL); got != custom {
		t.Fatalf("custom url was rewritten to %q", got)
	}
}

// 空值保持为空，交给下游回落到内置地址。
func TestMigrateFeedURLKeepsEmpty(t *testing.T) {
	if got := migrateFeedURL(""); got != "" {
		t.Fatalf("empty url became %q", got)
	}
}

// 旧域名下的未知文件不再可用，迁成空串以回落到默认地址。
func TestMigrateFeedURLDropsUnknownLegacyFile(t *testing.T) {
	legacy := "https://app.zhi-wo.com/app/xin-skill-vault-new/removed.json"
	if got := migrateFeedURL(legacy); got != "" {
		t.Fatalf("unknown legacy url became %q, want empty", got)
	}
}
