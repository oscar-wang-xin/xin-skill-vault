//go:build windows

package main

import "strings"

// 界面语言：跟随主程序 config.json 的 language 字段。
//
// 判定口径与主程序一致：frontend/src/lib/i18n.ts 的 setLocale 是**精确匹配**
// `lang === "en"` 才算英文，其余一律中文（默认的 "zh-CN"、空值都是中文）。这里
// 只是多做了 TrimSpace + 大小写不敏感，防手改配置时多打了空格或写成 "EN"；
// 但 "en-US" / "en-GB" 这类**不算英文** —— 以前用 HasPrefix("en") 把它们判成英文，
// 于是 config.json 写成 "en-US" 时主程序界面中文、浮窗英文，两边不一致。
//
// xin-helper 自己不在 hud.json 里另存语言：主程序改语言 → config.json 变 → watchConfig 看到
// 文件变了就调用 setHelperLanguage（在主线程里）并重绘。
var helperEnglish bool

// setHelperLanguage 设置界面语言；返回是否发生变化（调用方据此决定要不要重绘）。
func setHelperLanguage(lang string) bool {
	en := strings.EqualFold(strings.TrimSpace(lang), "en")
	changed := en != helperEnglish
	helperEnglish = en
	return changed
}

// L 按当前界面语言返回中文或英文文案。
func L(zh, en string) string {
	if helperEnglish {
		return en
	}
	return zh
}
