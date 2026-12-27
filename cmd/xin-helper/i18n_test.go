//go:build windows

package main

import (
	"strings"
	"sync"
	"testing"
)

func TestSetHelperLanguage(t *testing.T) {
	defer setHelperLanguage("zh")

	cases := []struct {
		lang string
		en   bool
	}{
		{"zh", false},
		{"zh-CN", false},
		{"", false},
		{"en", true},
		// 主程序 frontend/src/lib/i18n.ts 是精确匹配 `lang === "en"`：en-US / en-GB 这类
		// 手改出来的值在主程序那边是中文，浮窗也得是中文（第三轮 A#5）。
		{"en-US", false},
		{"en-GB", false},
		// 与主程序 / 前端 / 托盘一个口径：精确 en 才算英文，大小写、空格都不放过
		{" EN ", false},
		{"EN", false},
	}
	for _, tc := range cases {
		setHelperLanguage(tc.lang)
		if helperEnglish.Load() != tc.en {
			t.Errorf("setHelperLanguage(%q) -> english=%v, want %v", tc.lang, helperEnglish.Load(), tc.en)
		}
	}

	setHelperLanguage("zh")
	if got := L("中文", "English"); got != "中文" {
		t.Errorf("zh L() = %q", got)
	}
	if !setHelperLanguage("en") {
		t.Error("切到 en 应报告 changed=true")
	}
	if setHelperLanguage("en") {
		t.Error("已经是英文时再设英文不该报告 changed")
	}
	if got := L("中文", "English"); got != "English" {
		t.Errorf("en L() = %q", got)
	}
	if !setHelperLanguage("en-US") {
		t.Error("en-US 算中文：从英文切过去应该报告 changed=true")
	}
	if got := L("中文", "English"); got != "中文" {
		t.Errorf("en-US 应该是中文，L() = %q", got)
	}
}

// 快捷键注册失败的展示串按**当前**语言现拼：结构化记录（组合键 + 系统错误）不变，
// 切语言后同一份记录要给出另一语言的整句（第三轮 A#2）。
func TestHotkeyFailureTextFollowsLanguage(t *testing.T) {
	defer setHelperLanguage("zh")
	fs := []hotkeyFailure{
		{Combo: "Ctrl+Alt+P", Detail: "already registered"},
		{Combo: "Ctrl+Alt+S", Detail: ""},
	}

	setHelperLanguage("zh")
	zh := hotkeyFailureText(fs)
	if !strings.Contains(zh, "Ctrl+Alt+P") || !strings.Contains(zh, "；") {
		t.Errorf("中文展示串不对：%q", zh)
	}
	if combos := hotkeyFailureCombos(fs); combos != "Ctrl+Alt+P, Ctrl+Alt+S" {
		t.Errorf("写进 hud-status.json 的组合键应该是语言中立的：%q", combos)
	}

	setHelperLanguage("en")
	en := hotkeyFailureText(fs)
	if !strings.Contains(en, "could not be registered") || !strings.Contains(en, "; ") {
		t.Errorf("英文展示串不对：%q", en)
	}
	if strings.Contains(en, "没能注册") || strings.Contains(en, "；") {
		t.Errorf("英文展示串里不该有中文/中文分号：%q", en)
	}
	if hotkeyFailureCombos(fs) != "Ctrl+Alt+P, Ctrl+Alt+S" {
		t.Error("组合键不该跟着语言变")
	}
	if got := hotkeyFailureText(nil); got != "" {
		t.Errorf("没有失败时应该是空串，得到 %q", got)
	}
}

// 页脚条数：英文分单复数，中文不分。
func TestPromptCountText(t *testing.T) {
	defer setHelperLanguage("zh")

	setHelperLanguage("zh")
	for _, tc := range []struct {
		n    int
		want string
	}{{1, "共 1 条"}, {3, "共 3 条"}, {0, "共 0 条"}} {
		if got := promptCountText(tc.n); got != tc.want {
			t.Errorf("zh promptCountText(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}

	setHelperLanguage("en")
	for _, tc := range []struct {
		n    int
		want string
	}{{1, "1 prompt"}, {3, "3 prompts"}, {0, "0 prompts"}} {
		if got := promptCountText(tc.n); got != tc.want {
			t.Errorf("en promptCountText(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

// 语言写入（watchConfig）与界面/后台读取（L、promptCountText）并发执行无数据竞争。
func TestHelperLanguageConcurrentAccess(t *testing.T) {
	defer setHelperLanguage("zh")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				setHelperLanguage("en")
				setHelperLanguage("zh-CN")
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = L("中文", "English")
				_ = promptCountText(j % 3)
			}
		}()
	}
	wg.Wait()
}
