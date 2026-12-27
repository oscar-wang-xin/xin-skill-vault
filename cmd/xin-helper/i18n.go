//go:build windows

package main

import "sync/atomic"

// 界面语言：跟随主程序 config.json 的 language 字段。
//
// 判定口径三处统一为**精确匹配** `lang == "en"` 才算英文，其余一律中文（默认的
// "zh-CN"、空值、"en-US"、"EN"、" en " 都是中文）：主程序前端 setLocale、
// 主程序托盘（根目录 i18n.go）、这里。以前这里用 EqualFold+TrimSpace，"EN" 在浮窗是英文、
// 在主窗口是中文 —— 现在统一，别让界面和托盘说两种语言。
//
// xin-helper 自己不在 hud.json 里另存语言：主程序改语言 → config.json 变 → watchConfig 看到
// 文件变了就调用 setHelperLanguage（在主线程里）并重绘。
// 用 atomic.Bool：语言写入与界面/后台并发读取都无数据竞争。
var helperEnglish atomic.Bool

// setHelperLanguage 设置界面语言；返回是否发生变化（调用方据此决定要不要重绘）。
func setHelperLanguage(lang string) bool {
	en := lang == "en"
	return helperEnglish.Swap(en) != en
}

// L 按当前界面语言返回中文或英文文案。
func L(zh, en string) string {
	if helperEnglish.Load() {
		return en
	}
	return zh
}
