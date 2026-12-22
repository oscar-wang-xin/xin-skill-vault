package main

import "testing"

func TestNativeTextsFollowLanguage(t *testing.T) {
	zh, en := nativeTextsFor("zh"), nativeTextsFor("en")
	for _, c := range []struct{ name, zh, en string }{
		{"PromptWindow", zh.PromptWindow, en.PromptWindow},
		{"SelectionHelper", zh.SelectionHelper, en.SelectionHelper},
		{"OpenMainWindow", zh.OpenMainWindow, en.OpenMainWindow},
		{"Settings", zh.Settings, en.Settings},
		{"Quit", zh.Quit, en.Quit},
	} {
		if c.zh == "" || c.en == "" {
			t.Errorf("%s 有空文案 zh=%q en=%q", c.name, c.zh, c.en)
		}
		if c.zh == c.en {
			t.Errorf("%s 中英文一样：%q", c.name, c.en)
		}
	}

	// 判定口径与前端 setLocale 一致：只有精确的 en 才算英文
	for _, lang := range []string{"zh", "zh-CN", "en-US", "en ", "", "EN"} {
		if got := nativeTextsFor(lang); got != nativeTextsZH {
			t.Errorf("nativeTextsFor(%q) 应该是中文，得到 %+v", lang, got)
		}
	}
	if got := nativeTextsFor("en"); got != nativeTextsEN {
		t.Errorf("nativeTextsFor(\"en\") 应该是英文，得到 %+v", got)
	}
}
