package main

// 主程序 Go 侧的界面文案语言包（原生托盘菜单等）。
//
// 前端有自己的一份语言包（frontend/src/i18n/messages.*.ts），原生菜单读不到那边，
// 所以 Go 侧也维护一份：中文、英文各一套，按 config.json 的 language 选。
// 判定口径与前端 frontend/src/lib/i18n.ts 的 setLocale 一致：**精确等于 "en" 才算英文**，
// 其余（"zh"、"zh-CN"、"en-US"、空值…）一律中文 —— 别让两边出现「界面中文、菜单英文」的错位。
//
// 加新文案时：nativeTexts 的两份（ZH/EN）都要加，不要在 main.go 里写死中文。

type nativeTexts struct {
	PromptWindow    string // 托盘：提示词浮窗（勾选项）
	SelectionHelper string // 托盘：划词助手（勾选项）
	OpenMainWindow  string // 托盘：打开主窗口
	Settings        string // 托盘：配置（打开设置页）
	Quit            string // 托盘：退出
}

var nativeTextsZH = nativeTexts{
	PromptWindow:    "提示词浮窗",
	SelectionHelper: "划词助手",
	OpenMainWindow:  "打开主窗口",
	Settings:        "配置",
	Quit:            "退出",
}

var nativeTextsEN = nativeTexts{
	PromptWindow:    "Prompt window",
	SelectionHelper: "Selection helper",
	OpenMainWindow:  "Open main window",
	Settings:        "Settings",
	Quit:            "Quit",
}

// nativeTextsFor 按 config.json 的 language 取语言包（精确 "en" 才算英文，与前端一致）。
func nativeTextsFor(language string) nativeTexts {
	if language == "en" {
		return nativeTextsEN
	}
	return nativeTextsZH
}
