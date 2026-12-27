package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/errmsg"
)

func TestInitLanguageTranslatesToolErrorsWithoutLeakingConfig(t *testing.T) {
	prev := errmsg.English()
	t.Cleanup(func() {
		if prev {
			errmsg.SetLanguage("en")
		} else {
			errmsg.SetLanguage("zh-CN")
		}
	})

	home := t.TempDir()
	cfg := filepath.Join(home, ".xin-skill-vault", "config.json")
	mustDir(t, filepath.Dir(cfg))
	mustWrite(t, cfg, `{"language":"en","mcpAllowWrite":false,"recommendUrl":"https://private.example/secret"}`)

	srv, err := New(Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if !errmsg.English() {
		t.Fatal("expected English language from config.json")
	}

	// 默认关闭写工具，英文界面应返回英文 E_WRITE_DISABLED 且不泄露 config.json 其它字段。
	res := call(t, srv, "save_prompt", map[string]any{"title": "t", "body": "b"}, true)
	text, _ := res["error"].(string)
	if !strings.Contains(text, "E_WRITE_DISABLED") || !strings.Contains(text, "MCP write tools are disabled") {
		t.Fatalf("expected English E_WRITE_DISABLED, got %q", text)
	}
	if strings.Contains(text, "private.example") {
		t.Fatalf("config.json private field leaked: %q", text)
	}

	// 中文配置应保留中文原文。
	mustWrite(t, cfg, `{"language":"zh-CN","mcpAllowWrite":false}`)
	initLanguage(cfg)
	if errmsg.English() {
		t.Fatal("expected Chinese language from config.json")
	}
	res = call(t, srv, "save_prompt", map[string]any{"title": "t", "body": "b"}, true)
	text, _ = res["error"].(string)
	if !strings.Contains(text, "MCP 写工具已关闭") {
		t.Fatalf("expected Chinese E_WRITE_DISABLED, got %q", text)
	}
	_ = os.Remove(cfg)
}
