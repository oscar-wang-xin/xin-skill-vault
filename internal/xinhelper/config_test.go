package xinhelper

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultConfigMatchesDesign(t *testing.T) {
	c := DefaultConfig()
	if c.Enabled {
		t.Error("Enabled 默认应为 false")
	}
	if c.Edge != "right" || c.Y != 0.5 {
		t.Errorf("默认位置应为右边缘垂直居中，得到 edge=%q y=%v", c.Edge, c.Y)
	}
	if c.DefaultExpanded {
		t.Error("默认应为收起成图标")
	}
	if !c.HoverExpand || !c.WordHandle || !c.RestoreClipboard {
		t.Error("悬停展开 / 划词把手 / 插入后恢复剪贴板 默认都应开")
	}
	if c.ToggleHotkey != "Ctrl+Alt+P" || c.CollectHotkey != "Ctrl+Alt+S" {
		t.Errorf("默认快捷键不对：%q / %q", c.ToggleHotkey, c.CollectHotkey)
	}
	if c.CollectCategoryMode != "last" {
		t.Errorf("收集分类默认应为 last，得到 %q", c.CollectCategoryMode)
	}
}

func TestLoadConfigMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "hud.json"))
	if err != nil {
		t.Fatalf("文件不存在应返回默认值且 err=nil：%v", err)
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Errorf("应等于默认配置：%+v", cfg)
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "hud.json")
	want := DefaultConfig()
	want.Enabled = true
	want.Edge = "left"
	want.Y = 0.3
	want.LastCollectCategory = "开发"
	want.FixedCategory = "项目"
	want.CollectCategoryMode = "fixed"

	if err := SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip 不一致：got %+v want %+v", got, want)
	}
}

func TestLoadConfigNormalizesBadValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")
	bad := []byte(`{"edge":"diagonal","y":3,"toggleHotkey":"","collectHotkey":" ","collectCategoryMode":"random","fixedCategory":""}`)
	if err := os.WriteFile(path, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	def := DefaultConfig()
	if cfg.Edge != def.Edge || cfg.Y != def.Y {
		t.Errorf("edge/y 应回落默认：%+v", cfg)
	}
	if cfg.ToggleHotkey != def.ToggleHotkey || cfg.CollectHotkey != def.CollectHotkey {
		t.Errorf("空快捷键应回落默认：%+v", cfg)
	}
	if cfg.CollectCategoryMode != "last" || cfg.FixedCategory != "未分类" {
		t.Errorf("分类配置应回落默认：%+v", cfg)
	}
}

func TestResolveCollectCategory(t *testing.T) {
	last := Config{CollectCategoryMode: "last", LastCollectCategory: "开发"}
	if got := last.ResolveCollectCategory(); got != "开发" {
		t.Errorf("last 模式应取上次分类，得到 %q", got)
	}
	noLast := Config{CollectCategoryMode: "last"}
	if got := noLast.ResolveCollectCategory(); got != "未分类" {
		t.Errorf("没有上次分类时应回落 未分类，得到 %q", got)
	}
	fixed := Config{CollectCategoryMode: "fixed", FixedCategory: "项目", LastCollectCategory: "开发"}
	if got := fixed.ResolveCollectCategory(); got != "项目" {
		t.Errorf("fixed 模式应取固定分类，得到 %q", got)
	}
}

// 浮标位置与面板尺寸要能存进 hud.json 再读回来（C10）。
func TestLayoutFieldsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")
	x, y := -1180, 320 // 副屏在左边时是负坐标
	want := DefaultConfig()
	want.IconX, want.IconY = &x, &y
	want.UserW = 412
	want.UserH = 640

	if err := SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.IconX == nil || got.IconY == nil || *got.IconX != *want.IconX || *got.IconY != *want.IconY ||
		got.UserW != want.UserW || got.UserH != want.UserH {
		t.Errorf("位置/尺寸没存住：got %+v want %+v", got, want)
	}
}

// 记住的位置正好是 (0,0) 时不能当成「还没记过」（C#8：0 不能当哨兵）。
func TestIconPosZeroIsRemembered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")
	x, y := 0, 0
	want := DefaultConfig()
	want.IconX, want.IconY = &x, &y
	if err := SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"iconX": 0`) || !strings.Contains(string(raw), `"iconY": 0`) {
		t.Errorf("(0,0) 也要写进 JSON：%s", raw)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.IconX == nil || got.IconY == nil || *got.IconX != 0 || *got.IconY != 0 {
		t.Errorf("(0,0) 读回来应该是「记住过 0」：%+v", got)
	}
}

// 没记过位置时两个字段是 nil（JSON 里没有这两个键）。
func TestIconPosUnsetIsNil(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "hud.json"))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.IconX != nil || cfg.IconY != nil {
		t.Errorf("没记过位置应该是 nil：%v %v", cfg.IconX, cfg.IconY)
	}
}

// 没记过位置时（0）不写进 JSON：老版本读到的文件不该多出这些字段（C10 的 omitempty）。
func TestLayoutFieldsOmittedWhenUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")
	if err := SaveConfig(path, DefaultConfig()); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"iconX", "iconY", "userW", "userH"} {
		if strings.Contains(string(raw), `"`+key+`"`) {
			t.Errorf("未设置时不该写出 %q：%s", key, raw)
		}
	}
}

// UpdateConfig 只改自己那几个字段：主程序同时写进去的开关（enabled 等）不能被冲掉（C8）。
func TestUpdateConfigKeepsOtherFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud.json")

	// 主程序保存：enabled=true、edge=left、快捷键改了
	mainSaved := DefaultConfig()
	mainSaved.Enabled = true
	mainSaved.Edge = "left"
	mainSaved.ToggleHotkey = "Ctrl+Shift+X"
	if err := SaveConfig(path, mainSaved); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	// 浮窗只改自己的两个字段（哪怕内存里还是旧快照）
	got, err := UpdateConfig(path, func(c *Config) {
		c.LastCollectCategory = "开发"
		x, y := 100, 200
		c.IconX, c.IconY = &x, &y
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	if !got.Enabled || got.Edge != "left" || got.ToggleHotkey != "Ctrl+Shift+X" {
		t.Errorf("主程序写的字段被冲掉了：%+v", got)
	}
	if got.LastCollectCategory != "开发" || got.IconX == nil || *got.IconX != 100 || got.IconY == nil || *got.IconY != 200 {
		t.Errorf("自己的字段没写进去：%+v", got)
	}

	onDisk, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !onDisk.Enabled || onDisk.Edge != "left" || onDisk.LastCollectCategory != "开发" {
		t.Errorf("盘上的内容不对：%+v", onDisk)
	}
}

// UpdateConfig 在文件不存在时从默认值开始（首次运行）。
func TestUpdateConfigCreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hud.json")
	got, err := UpdateConfig(path, func(c *Config) {
		y := 77
		c.IconY = &y
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	if got.IconY == nil || *got.IconY != 77 || got.Edge != DefaultConfig().Edge {
		t.Errorf("应从默认值开始再改字段：%+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("应该写出文件：%v", err)
	}
}

// 读盘失败（不是「文件不存在」）时不能拿默认值把用户的 hud.json 整份覆盖掉（C#5）。
func TestUpdateConfigReadFailureDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hud.json")
	// 半截 / 坏 JSON：LoadConfig 会返回默认值 + err
	broken := []byte(`{"enabled":true,"edge":"left","toggleHot`)
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		t.Fatal(err)
	}

	called := false
	_, err := UpdateConfig(path, func(c *Config) {
		called = true
		c.LastCollectCategory = "开发"
	})
	if err == nil {
		t.Fatal("读盘失败时 UpdateConfig 应返回错误")
	}
	if called {
		t.Error("读不到盘上的内容时不该调用 mutate（改了也无处可写）")
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(raw) != string(broken) {
		t.Errorf("盘上的内容被覆盖了：%s", raw)
	}
}

// 读改写过程中文件被另一个进程（主程序）改过 → 重读重改，别把对方刚写的内容冲掉（C#9）。
func TestUpdateConfigRetriesWhenFileChanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hud.json")
	mainSaved := DefaultConfig()
	mainSaved.Enabled = true
	if err := SaveConfig(path, mainSaved); err != nil {
		t.Fatal(err)
	}

	// mutate 里的第一件事模拟主程序在窗口期写盘（enabled=false + 改快捷键）
	attempts := 0
	got, err := UpdateConfig(path, func(c *Config) {
		attempts++
		if attempts == 1 {
			other := *c
			other.Enabled = false
			other.ToggleHotkey = "Ctrl+Shift+Q"
			if err := SaveConfig(path, other); err != nil {
				t.Fatalf("模拟主程序保存: %v", err)
			}
		}
		c.LastCollectCategory = "开发"
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	if attempts < 2 {
		t.Errorf("发现文件被改过应该重试，只试了 %d 次", attempts)
	}
	if got.Enabled {
		t.Error("重试后应该看到主程序写进去的 enabled=false")
	}
	if got.ToggleHotkey != "Ctrl+Shift+Q" {
		t.Errorf("重试后应该看到主程序写进去的快捷键，得到 %q", got.ToggleHotkey)
	}
	if got.LastCollectCategory != "开发" {
		t.Errorf("自己的字段没写进去：%+v", got)
	}
}

// 原子写不留临时文件，临时文件名每次都不一样（两个进程同时写不会互相改名，C8）。
func TestSaveConfigLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hud.json")
	for i := 0; i < 3; i++ {
		if err := SaveConfig(path, DefaultConfig()); err != nil {
			t.Fatalf("SaveConfig: %v", err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "hud.json" {
			t.Errorf("残留了临时文件：%s", e.Name())
		}
	}
	if a, b := WriteTempName(path), WriteTempName(path); a == b {
		t.Errorf("临时文件名应该每次都不同：%q", a)
	}
}
