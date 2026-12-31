package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// GetHelperStatus 读 hud-status.json 的 hotkeyError；文件不存在或坏了都返回零值。
func TestGetHelperStatusReadsHotkeyError(t *testing.T) {
	paths := appdir.Paths{AppDir: t.TempDir()}
	svc := &Service{paths: paths}

	// 文件不存在：返回零值，不报错。
	if got := svc.GetHelperStatus(); got.HotkeyError != "" {
		t.Fatalf("missing status file should give zero value, got %+v", got)
	}

	raw, _ := json.Marshal(map[string]string{"hotkeyError": "Ctrl+Alt+P 已被其他程序占用"})
	if err := os.WriteFile(filepath.Join(paths.AppDir, "hud-status.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetHelperStatus(); got.HotkeyError != "Ctrl+Alt+P 已被其他程序占用" {
		t.Fatalf("status = %+v", got)
	}

	// 坏 JSON：仍然返回零值，不能让设置页报错。
	if err := os.WriteFile(filepath.Join(paths.AppDir, "hud-status.json"), []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetHelperStatus(); got.HotkeyError != "" {
		t.Fatalf("broken status file should give zero value, got %+v", got)
	}
}

// 保存浮窗配置时，xin-helper 自己写在 hud.json 里的扩展字段不能被抹掉。
func TestSaveHelperConfigKeepsHelperExtras(t *testing.T) {
	paths := appdir.Paths{AppDir: t.TempDir()}
	svc := &Service{paths: paths}

	// 模拟浮窗写过的 hud.json：除了主程序认识的字段，还有它自己的字段
	// （浮标位置 iconX/iconY、面板尺寸 userW/userH）与将来可能新增的未知字段。
	original := `{
  "enabled": false,
  "edge": "left",
  "y": 0.25,
  "toggleHotkey": "Ctrl+Alt+P",
  "collectHotkey": "Ctrl+Alt+S",
  "iconX": 12,
  "iconY": 20,
  "userW": 420,
  "userH": 640,
  "someFutureField": "keep-me"
}
`
	path := filepath.Join(paths.AppDir, "hud.json")
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	req := svc.GetHelperConfig()
	if req.Edge != "left" || req.Y != 0.25 {
		t.Fatalf("existing values should be read back: %+v", req)
	}
	req.WordHandle = false
	req.Edge = "bottom"
	saved, err := svc.SaveHelperConfig(req)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Edge != "bottom" || saved.WordHandle {
		t.Fatalf("saved = %+v", saved)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("hud.json is not valid JSON: %v", err)
	}
	for key, want := range map[string]float64{"iconX": 12, "iconY": 20, "userW": 420, "userH": 640} {
		got, ok := onDisk[key]
		if !ok {
			t.Fatalf("%s (xin-helper's own field) was dropped: %s", key, raw)
		}
		if value, ok := got.(float64); !ok || value != want {
			t.Fatalf("%s = %v, want %v", key, got, want)
		}
	}
	// 主程序完全不认识的键也要原样留着（xin-helper 以后加的字段同样靠这条）。
	if onDisk["someFutureField"] != "keep-me" {
		t.Fatalf("unknown field was dropped: %s", raw)
	}
	if onDisk["edge"] != "bottom" {
		t.Fatalf("edge = %v, want bottom", onDisk["edge"])
	}
	if value, ok := onDisk["wordHandle"].(bool); !ok || value {
		t.Fatalf("wordHandle = %v, want false", onDisk["wordHandle"])
	}
}

// DTO 里没有的字段在保存后保持原值（不是被零值覆盖）。
func TestSaveHelperConfigKeepsFieldsMissingFromDTO(t *testing.T) {
	paths := appdir.Paths{AppDir: t.TempDir()}
	svc := &Service{paths: paths}

	path := filepath.Join(paths.AppDir, "hud.json")
	if err := os.WriteFile(path, []byte(`{"edge":"top","y":0.4,"lastCollectCategory":"办公","userW":500}`), 0o600); err != nil {
		t.Fatal(err)
	}
	req := svc.GetHelperConfig()
	req.Enabled = false
	if _, err := svc.SaveHelperConfig(req); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	if onDisk["edge"] != "top" || onDisk["lastCollectCategory"] != "办公" {
		t.Fatalf("existing values lost: %s", raw)
	}
	if value, ok := onDisk["userW"].(float64); !ok || value != 500 {
		t.Fatalf("userW = %v, want 500", onDisk["userW"])
	}
}

// hud.json 坏掉时保存要能恢复：当成空对象重写一份。
func TestSaveHelperConfigRecoversFromBrokenFile(t *testing.T) {
	paths := appdir.Paths{AppDir: t.TempDir()}
	svc := &Service{paths: paths}
	path := filepath.Join(paths.AppDir, "hud.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := ipc.HelperConfigDTO{Edge: "right", Y: 0.5, ToggleHotkey: "Ctrl+Alt+P", CollectHotkey: "Ctrl+Alt+S"}
	if _, err := svc.SaveHelperConfig(req); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("hud.json should be valid JSON again: %v", err)
	}
	if onDisk["edge"] != "right" {
		t.Fatalf("edge = %v", onDisk["edge"])
	}
}

// HealHelperIfMissing：未启用（无 hud.json）或主程序正在退出时都不该拉浮窗。
func TestHealHelperIfMissingSkipsWhenDisabledOrQuitting(t *testing.T) {
	paths := appdir.Paths{AppDir: t.TempDir()}
	svc := &Service{paths: paths}

	// 没有 hud.json → 默认 enabled=false → 不拉。
	if svc.HealHelperIfMissing() {
		t.Fatal("no config: should not heal")
	}

	// enabled=true 但主程序正在退出 → 不拉。
	if err := os.WriteFile(filepath.Join(paths.AppDir, "hud.json"), []byte(`{"enabled": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.quitting.Store(true)
	if svc.HealHelperIfMissing() {
		t.Fatal("quitting: should not heal")
	}
}
