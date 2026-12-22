package xinhelper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatusPath(t *testing.T) {
	dir := t.TempDir()
	if got, want := StatusPath(dir), filepath.Join(dir, "hud-status.json"); got != want {
		t.Errorf("StatusPath = %q, want %q", got, want)
	}
}

// 快捷键注册失败 → 写出 {"hotkeyError":"Ctrl+Alt+P"}（语言中立的组合键），主程序设置页
// 用自己的界面语言套模板（C11 / 第三轮 A#2）。
func TestSaveStatusWritesHotkeyError(t *testing.T) {
	path := StatusPath(t.TempDir())
	if err := SaveStatus(path, Status{HotkeyError: "Ctrl+Alt+P"}); err != nil {
		t.Fatalf("SaveStatus: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("应该写出状态文件：%v", err)
	}
	if !strings.Contains(string(raw), `"hotkeyError"`) || !strings.Contains(string(raw), "Ctrl+Alt+P") {
		t.Errorf("内容不对：%s", raw)
	}
	if got := LoadStatus(path); got.HotkeyError != "Ctrl+Alt+P" {
		t.Errorf("LoadStatus = %+v", got)
	}
}

// 旧版本浮窗写的「整句」状态文件仍然读得出来（字段名和类型都没变）：
// 主程序会把它原样嵌进模板，等浮窗下次启动/换语言时覆盖成新格式。
func TestLoadStatusReadsLegacyLocalizedSentence(t *testing.T) {
	path := StatusPath(t.TempDir())
	legacy := `{"hotkeyError":"Ctrl+Alt+P 没能注册（可能被别的程序占了）: 已被占用"}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadStatus(path); !strings.Contains(got.HotkeyError, "Ctrl+Alt+P") {
		t.Errorf("旧文件应该还能读出组合键：%+v", got)
	}
}

// 注册成功（HotkeyError 为空）→ 把状态文件删掉，别留旧错误。
func TestSaveStatusClearsFileOnSuccess(t *testing.T) {
	dir := t.TempDir()
	path := StatusPath(dir)
	if err := SaveStatus(path, Status{HotkeyError: "boom"}); err != nil {
		t.Fatalf("SaveStatus: %v", err)
	}
	if err := SaveStatus(path, Status{}); err != nil {
		t.Fatalf("SaveStatus(空): %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("成功后应该删掉状态文件，stat err = %v", err)
	}
	// 已经没有文件了，再存一次空状态也不该报错
	if err := SaveStatus(path, Status{}); err != nil {
		t.Errorf("删不存在的文件不该报错：%v", err)
	}
}

// 文件不存在 / 内容坏了都当成「一切正常」。
func TestLoadStatusMissingOrBroken(t *testing.T) {
	dir := t.TempDir()
	if got := LoadStatus(filepath.Join(dir, "nope.json")); got.HotkeyError != "" {
		t.Errorf("没有文件时应该是零值：%+v", got)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadStatus(bad); got.HotkeyError != "" {
		t.Errorf("坏文件时应该是零值：%+v", got)
	}
}

// 浮窗被藏起来时状态文件要留着（主程序托盘「提示词浮窗」的勾选读它：hidden=true 就不勾）。
// 只有「没有热键错误 + 没被藏起来」两个都是零值才删文件。
func TestSaveStatusKeepsHiddenState(t *testing.T) {
	path := StatusPath(t.TempDir())
	if err := SaveStatus(path, Status{Hidden: true}); err != nil {
		t.Fatalf("SaveStatus: %v", err)
	}
	if st := LoadStatus(path); !st.Hidden {
		t.Error("应该读回 hidden=true")
	}
	if err := SaveStatus(path, Status{}); err != nil {
		t.Fatalf("SaveStatus: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("全空状态应该把文件删掉")
	}
}
