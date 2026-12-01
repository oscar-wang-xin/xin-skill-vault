package config

import (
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
