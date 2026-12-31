//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/xinhelper"
)

// 面板「退出」必须把 hud.json 的 enabled 一起关掉，否则设置里还是「启用」、浮标却没了。
func TestDisableEnabledFromPanel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")
	initial := `{
  "enabled": true,
  "edge": "left",
  "toggleHotkey": "Ctrl+Alt+P",
  "iconX": 12,
  "iconY": 20
}`
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	disableEnabledFromPanel(path)

	got, err := xinhelper.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Enabled {
		t.Fatal("enabled should be false after panel quit")
	}
	if got.Edge != "left" || got.ToggleHotkey != "Ctrl+Alt+P" {
		t.Fatalf("other fields changed: %+v", got)
	}

	// path 为空：不写、不崩。
	disableEnabledFromPanel("")
}
