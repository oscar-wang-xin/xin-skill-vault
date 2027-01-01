//go:build windows

package main

// ---------- 主题色 ----------
//
// 候选与主程序 10 个主题完全同一份列表、同一份色值（frontend/src/styles/base.css：
// bg / accent / accent-hover / row-selected）。浮窗按主题只覆盖这几支颜色，
// 其余（文字、边框、玻璃）沿用浅色 / 深色两套基础色板。
type themeSpec struct {
	id          string
	dark        bool
	bg          uint32
	accent      uint32
	accentHover uint32
	accentSoft  uint32 // 选中行底色
}

var helperThemes = []themeSpec{
	{id: "mech-gray", bg: 0xF6F7F8, accent: 0x3F4653, accentHover: 0x2B313B, accentSoft: 0xE8EEF9},
	{id: "business-blue", bg: 0xF6F8FC, accent: 0x2563EB, accentHover: 0x1D4ED8, accentSoft: 0xE4EDFF},
	{id: "mint", bg: 0xF5FAF8, accent: 0x0E9F74, accentHover: 0x0B8A64, accentSoft: 0xE0F7EF},
	{id: "alibaba-orange", bg: 0xFBF8F5, accent: 0xF0610A, accentHover: 0xD4530A, accentSoft: 0xFFF0E5},
	{id: "grape", bg: 0xF9F8FE, accent: 0x7C3AED, accentHover: 0x6D28D9, accentSoft: 0xF1EAFF},
	{id: "mech-amber", bg: 0xFAF8F3, accent: 0xD97706, accentHover: 0xB45309, accentSoft: 0xFFF4E1},
	{id: "china-red", bg: 0xFBF7F7, accent: 0xC8102E, accentHover: 0xA50D26, accentSoft: 0xFFE9EC},
	{id: "ink-black", bg: 0xF7F7F6, accent: 0x2B2F36, accentHover: 0x16191D, accentSoft: 0xECEEF0},
	{id: "porcelain-blue", bg: 0xF6F9FC, accent: 0x1F5FA8, accentHover: 0x174B86, accentSoft: 0xE6F0FA},
	{id: "night", dark: true, bg: 0x14161A, accent: 0x2F7BF0, accentHover: 0x4A8DFF, accentSoft: 0x1F3350},
}

// themeTitle 主题名：与主程序的中英名一致（i18n 的 settings.theme.*）。
func themeTitle(t themeSpec) string {
	switch t.id {
	case "business-blue":
		return L("商务蓝", "Business Blue")
	case "mint":
		return L("薄荷绿", "Mint")
	case "alibaba-orange":
		return L("阿里橙", "Alibaba Orange")
	case "grape":
		return L("葡萄紫", "Grape Purple")
	case "mech-amber":
		return L("机甲橙黄", "Mecha Orange")
	case "china-red":
		return L("中国红", "China Red")
	case "ink-black":
		return L("水墨黑", "Ink Black")
	case "porcelain-blue":
		return L("青花瓷", "Porcelain")
	case "night":
		return L("深色", "Dark")
	default:
		return L("机甲冷灰", "Mech Gray")
	}
}

func themeByID(id string) (themeSpec, bool) {
	for _, t := range helperThemes {
		if t.id == id {
			return t, true
		}
	}
	return themeSpec{}, false
}

var (
	curThemeID  string // 已应用的色板 id（applyTheme 去重用）
	mainThemeID string // 主程序 config.json 的 theme：浮窗「跟随主程序」时用它
)

// followThemeID 主程序主题 id；空 / 未知按 mech-gray。
func followThemeID() string {
	if _, ok := themeByID(mainThemeID); ok {
		return mainThemeID
	}
	return "mech-gray"
}

// resolveTheme 浮窗当前该用的主题：hud.json 里自己选过（theme 非空）就用它，否则跟随主程序。
func resolveTheme() themeSpec {
	if cfg := snapshotCfg(); cfg.Theme != "" {
		if t, ok := themeByID(cfg.Theme); ok {
			return t
		}
	}
	t, _ := themeByID(followThemeID())
	return t
}

// applyTheme 应用色板；变了返回 true 并 bump themeSig（面板 / 划词条 / 菜单按新色板重画）。
func applyTheme(t themeSpec) bool {
	if t.id == curThemeID {
		return false
	}
	curThemeID = t.id
	paintTheme(t)
	if h.themeSig != nil {
		h.themeSig.Update(func(n int) int { return n + 1 })
	}
	return true
}
