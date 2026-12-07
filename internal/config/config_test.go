package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, err := Load(path, "/tmp/prompts")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Version != Version || cfg.PromptRoot != "/tmp/prompts" || cfg.Theme == "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

// 老版本的配置文件没有 recommendUrl，读取时应补上内置地址，
// 否则升级后的用户打开「推荐」页会看到空清单。
func TestLoadFillsRecommendURLForOlderConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	legacy := []byte(`{"version":1,"promptRoot":"/tmp/prompts","theme":"ink"}`)
	if err := os.WriteFile(path, legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, "/tmp/prompts")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RecommendURL != DefaultRecommendURL {
		t.Fatalf("recommendUrl = %q, want the built-in feed", cfg.RecommendURL)
	}
	if cfg.Theme != "ink" {
		t.Fatalf("theme = %q, legacy value should be kept", cfg.Theme)
	}
}

// 用户主动清空推荐地址时，不应被默认值覆盖回来。
func TestLoadKeepsEmptyRecommendURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := []byte(`{"version":1,"recommendUrl":""}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, "/tmp/prompts")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RecommendURL != "" {
		t.Fatalf("recommendUrl = %q, want empty", cfg.RecommendURL)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default("~/prompts")
	cfg.Theme = "ink"
	cfg.FontSize = 14
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path, "fallback")
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "ink" || got.FontSize != 14 || got.PromptRoot != cfg.PromptRoot {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}
