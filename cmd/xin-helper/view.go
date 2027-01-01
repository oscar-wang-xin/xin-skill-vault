//go:build windows

package main

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// ---------- 图形资源 ----------

const notebookSVG = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="3" width="14" height="18" rx="2"/><path d="M9 3v18"/><path d="M12.5 8h3.5M12.5 12h3.5M12.5 16h2"/></svg>`

// 置顶用「钉子」（pin），不是星星（星星是收藏的意思）。
const (
	iconCloseSVG = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>`
	iconPinSVG   = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M8.8 3.6h6.4"/><path d="M9.9 3.6v4.2L7 11h10l-2.9-3.2V3.6"/><path d="M12 11v8.8"/></svg>`
	iconPinOnSVG = `<svg viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M8.8 3.6h6.4"/><path d="M9.9 3.6v4.2L7 11h10l-2.9-3.2V3.6"/><path d="M12 11v8.8" fill="none"/></svg>`
)

var (
	svgNotebook = core.MustParseSVG([]byte(notebookSVG))
	svgClose    = core.MustParseSVG([]byte(iconCloseSVG))
	svgPin      = core.MustParseSVG([]byte(iconPinSVG))
	svgPinOn    = core.MustParseSVG([]byte(iconPinOnSVG))
)

// 分类下拉的小箭头（chevron down）
const iconChevronDownSVG = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>`

// 主题色 / 视图切换 / 勾选
const (
	iconPaletteSVG = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2.5C6.8 2.5 2.5 6.8 2.5 12S6.8 21.5 12 21.5c.9 0 1.6-.7 1.6-1.6 0-.4-.2-.8-.4-1.1-.3-.3-.4-.7-.4-1.1 0-.9.7-1.6 1.6-1.6h1.9c3 0 5.4-2.4 5.4-5.4 0-5-4.4-8.2-9.7-8.2z"/><circle cx="7.6" cy="11.6" r="1"/><circle cx="10.3" cy="7.8" r="1"/><circle cx="15" cy="8.2" r="1"/></svg>`
	iconGridSVG    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><rect x="3.5" y="3.5" width="7.2" height="7.2" rx="1.6"/><rect x="13.3" y="3.5" width="7.2" height="7.2" rx="1.6"/><rect x="3.5" y="13.3" width="7.2" height="7.2" rx="1.6"/><rect x="13.3" y="13.3" width="7.2" height="7.2" rx="1.6"/></svg>`
	iconListSVG    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M8.5 6h11.5M8.5 12h11.5M8.5 18h11.5"/><path d="M4.4 6h.01M4.4 12h.01M4.4 18h.01" stroke-width="2.6"/></svg>`
	iconCheckSVG   = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.6 4.6L19 7.4"/></svg>`
	iconInsertSVG  = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h1a3 3 0 0 1 3 3 3 3 0 0 1 3-3h1"/><path d="M13 20h-1a3 3 0 0 1-3-3 3 3 0 0 1-3 3H5"/><path d="M5 16H4a2 2 0 0 1-2-2v-4a2 2 0 0 1 2-2h1"/><path d="M13 8h7a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2h-7"/><path d="M9 7v10"/></svg>`
)

var svgChevronDown = core.MustParseSVG([]byte(iconChevronDownSVG))

var (
	svgPalette = core.MustParseSVG([]byte(iconPaletteSVG))
	svgGrid    = core.MustParseSVG([]byte(iconGridSVG))
	svgList    = core.MustParseSVG([]byte(iconListSVG))
	svgCheck   = core.MustParseSVG([]byte(iconCheckSVG))
	svgInsert  = core.MustParseSVG([]byte(iconInsertSVG))
)

// ---------- 配色 ----------
//
// 默认跟随主程序的 config.json theme；浮窗也能自己选（hud.json 的 theme，见 theme.go）。
// 浅色主题 = 浅底色板 + 该主题的 accent / bg / 选中行（与主程序 base.css 同值）；
// 深色（night）= 单独一套深色色板。

var (
	colBg          = core.RGB(0xF6F7F8)
	colSurface     = core.RGB(0xFFFFFF)
	colHover       = core.RGB(0xF4F5F7)
	colBorder      = core.RGB(0xE4E6EA)
	colBorderSoft  = core.RGB(0xEDEEF1)
	colText        = core.RGB(0x17191D)
	colMuted       = core.RGB(0x8D939E)
	colAccent      = core.RGB(0x3F4653)
	colAccentHover = core.RGB(0x2B313B)
	colAccentSoft  = core.RGB(0xE8EEF9)
	colWarning     = core.RGB(0xB45309)
	colOnAccent    = core.RGB(0xFFFFFF)

	// 拟物按钮（划词工具条）：上浅下深的微渐变、顶部内高光、悬停边框略深、按下渐变倒置
	colBtnTop         = core.RGB(0xFFFFFF)
	colBtnBottom      = core.RGB(0xEDEFF2)
	colBtnTopHover    = core.RGB(0xFFFFFF)
	colBtnBottomHover = core.RGB(0xE7EAEE)
	colBtnHi          = core.RGBA(0xFFFFFF, 0.85)
	colBorderStrong   = core.RGB(0xD6D9DE)
	colBarBorder      = core.RGB(0xC9CED6)
)

var (
	colOnAccentSoft = core.RGB(0x17191D)
)

// 液体玻璃（浮窗面板卡片）：半透明底、液体色斑、玻璃高光与暗部
// （色斑 *0 是同色透明色标，用来让色斑自然晕开）
var (
	colGlassBase   = core.RGBA(0xFFFFFF, 0.50)
	colGlassTop    = core.RGBA(0xFFFFFF, 0.92)
	colGlassBottom = core.RGBA(0xFFFFFF, 0.40)
	colGlassBlobA  = core.RGBA(0xFFFFFF, 0.72) // 右上：白（高光面）
	colGlassBlobA0 = core.RGBA(0xFFFFFF, 0)
	colGlassBlobB  = core.RGBA(0xFFFFFF, 0.50) // 左下：白
	colGlassBlobB0 = core.RGBA(0xFFFFFF, 0)
	colGlassBlobC  = core.RGBA(0xFFFFFF, 0.42) // 右下：白
	colGlassBlobC0 = core.RGBA(0xFFFFFF, 0)
	colGlassBlobD  = core.RGBA(0xFFFFFF, 0.30) // 左上：白
	colGlassBlobD0 = core.RGBA(0xFFFFFF, 0)
	colGlassRim    = core.RGBA(0xFFFFFF, 0.72) // 顶部边缘高光
	colGlassRimLow = core.RGBA(0xFFFFFF, 0.18) // 底部边缘柔光
	colGlassShadow = core.RGBA(0x000000, 0.16) // 外阴影
	colGlassHalo   = core.RGBA(0xFFFFFF, 0.45) // 白色光晕（外投影）
	// 浅色玻璃用 GlassClear：保色好（GlassRegular 会把浅底洗成近白）
	colGlassEffect = core.GlassClear
	// 悬停正文 tip 的玻璃底：比面板卡片实一点，防背后文字透上来影响阅读
	colTipBase = core.RGBA(0xFFFFFF, 0.70)
	// 卡片式列表：卡片顶部内高光
	colCardHi = core.RGBA(0xFFFFFF, 0.85)
)

// paintTheme 把整套 col* 色板按主题写一遍：深色主题用深色一套；其余用浅色底，
// 再用该主题的 bg / accent / accent-hover / 选中行 覆盖（与主程序同款主题色）。
func paintTheme(t themeSpec) {
	if t.dark {
		colBg = core.RGB(0x14161A)
		colSurface = core.RGB(0x1D2026)
		colHover = core.RGB(0x22262D)
		colBorder = core.RGB(0x2C323B)
		colBorderSoft = core.RGB(0x262B33)
		colText = core.RGB(0xE8EAEE)
		colMuted = core.RGB(0x7C8492)
		colAccent = core.RGB(0x2F7BF0)
		colAccentHover = core.RGB(0x4A8DFF)
		colAccentSoft = core.RGB(0x1F3350)
		colWarning = core.RGB(0xE0A44A)
		colOnAccent = core.RGB(0xFFFFFF)
		colBtnTop = core.RGB(0x2B3038)
		colBtnBottom = core.RGB(0x22262D)
		colBtnTopHover = core.RGB(0x333941)
		colBtnBottomHover = core.RGB(0x262B33)
		colBtnHi = core.RGBA(0xFFFFFF, 0.07)
		colBorderStrong = core.RGB(0x3A414B)
		colBarBorder = core.RGB(0x454D59)
		colGlassBase = core.RGBA(0x1E2229, 0.58)
		colGlassTop = core.RGBA(0xFFFFFF, 0.10)
		colGlassBottom = core.RGBA(0x0C0F14, 0.42)
		colGlassBlobA = core.RGBA(0xFFFFFF, 0.12)
		colGlassBlobA0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobB = core.RGBA(0xFFFFFF, 0.06)
		colGlassBlobB0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobC = core.RGBA(0xFFFFFF, 0.05)
		colGlassBlobC0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobD = core.RGBA(0xFFFFFF, 0.04)
		colGlassBlobD0 = core.RGBA(0xFFFFFF, 0)
		colGlassRim = core.RGBA(0xFFFFFF, 0.18)
		colGlassRimLow = core.RGBA(0x000000, 0.32)
		colGlassShadow = core.RGBA(0x000000, 0.5)
		colGlassEffect = core.GlassRegular
		colGlassHalo = core.RGBA(0xFFFFFF, 0.18)
		colTipBase = core.RGBA(0x1E2229, 0.74)
		colCardHi = core.RGBA(0xFFFFFF, 0.06)
	} else {
		colBg = core.RGB(0xF6F7F8)
		colSurface = core.RGB(0xFFFFFF)
		colHover = core.RGB(0xF4F5F7)
		colBorder = core.RGB(0xE4E6EA)
		colBorderSoft = core.RGB(0xEDEEF1)
		colText = core.RGB(0x17191D)
		colMuted = core.RGB(0x8D939E)
		colAccent = core.RGB(0x3F4653)
		colAccentHover = core.RGB(0x2B313B)
		colAccentSoft = core.RGB(0xE8EEF9)
		colWarning = core.RGB(0xB45309)
		colOnAccent = core.RGB(0xFFFFFF)
		colBtnTop = core.RGB(0xFFFFFF)
		colBtnBottom = core.RGB(0xEDEFF2)
		colBtnTopHover = core.RGB(0xFFFFFF)
		colBtnBottomHover = core.RGB(0xE7EAEE)
		colBtnHi = core.RGBA(0xFFFFFF, 0.85)
		colBorderStrong = core.RGB(0xD6D9DE)
		colBarBorder = core.RGB(0xC9CED6)
		colGlassBase = core.RGBA(0xFFFFFF, 0.50)
		colGlassTop = core.RGBA(0xFFFFFF, 0.92)
		colGlassBottom = core.RGBA(0xFFFFFF, 0.40)
		colGlassBlobA = core.RGBA(0xFFFFFF, 0.72)
		colGlassBlobA0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobB = core.RGBA(0xFFFFFF, 0.50)
		colGlassBlobB0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobC = core.RGBA(0xFFFFFF, 0.42)
		colGlassBlobC0 = core.RGBA(0xFFFFFF, 0)
		colGlassBlobD = core.RGBA(0xFFFFFF, 0.30)
		colGlassBlobD0 = core.RGBA(0xFFFFFF, 0)
		colGlassRim = core.RGBA(0xFFFFFF, 0.72)
		colGlassRimLow = core.RGBA(0xFFFFFF, 0.18)
		colGlassShadow = core.RGBA(0x000000, 0.16)
		colGlassEffect = core.GlassClear
		colGlassHalo = core.RGBA(0xFFFFFF, 0.45)
		colTipBase = core.RGBA(0xFFFFFF, 0.70)
		colCardHi = core.RGBA(0xFFFFFF, 0.85)
		// 主题色覆盖（主程序该主题下的 --bg / --accent / --accent-hover / --row-selected）
		colBg = core.RGB(t.bg)
		colAccent = core.RGB(t.accent)
		colAccentHover = core.RGB(t.accentHover)
		colAccentSoft = core.RGB(t.accentSoft)
	}
}

// ---------- 浮标（收起态） ----------

// IconView 44×44 的火箭图标（窗口 92×92，四周是阴影边）。
//
// 按住拖动走 View.OnPan（默认 10pt 阈值：超过它才算拖，之前的位移仍算点击 → 展开面板）；
// pan 一激活就接管这次按下，不会再触发 Image 的 OnPress。松手由 iconPan → snapIconToEdge 吸边。
func IconView(cx *core.Scope) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			return core.Style{
				FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				// 展开时放大融化、收起后弹回（缩放 / 透明度由 app.go 的 Tween 驱动）
				Opacity:   core.Alpha(float32(h.iconFade)),
				Transform: core.Transform{Scale: float32(h.iconScale)},
			}
		},
		OnPan:         h.iconPan,
		OnContextMenu: h.iconContextMenu,
		Children: []core.Node{
			core.Image{
				Source: core.ImageSource{Data: iconPNG},
				Style: core.Style{
					Width: core.Pt(iconSize), Height: core.Pt(iconSize),
					Hover: &core.Style{Opacity: core.Alpha(0.8)},
				},
				OnPress: func(core.PressEvent) { h.expandPanel() },
			},
		},
	}
}

// ---------- 液体玻璃面板卡片 ----------

// glassBlob 液体玻璃的一团径向色斑：从 (x%, y%) 的圆心晕开到 reach%，颜色由 c 渐隐到同色的透明 zero。
func glassBlob(x, y float32, c, zero core.Color, reach float32) core.Gradient {
	return core.Gradient{
		Kind:   core.GradientRadial,
		Circle: true,
		Center: core.ObjectPosition{
			X: core.PositionAxis{Offset: core.Pct(x)},
			Y: core.PositionAxis{Offset: core.Pct(y)},
		},
		Stops: []core.ColorStop{
			{Color: c, At: core.Pct(0)},
			{Color: zero, At: core.Pct(reach)},
		},
	}
}

// glassCardStyle 面板卡片的「液体玻璃」外观：半透明底 + 几团柔和色斑 + 顶部高光，
// 交给 NSGo 的 GlassEffect 做折射与边缘泛光；并挂上展开 / 收起的缩放与淡入动画。
func glassCardStyle() core.Style {
	h.themeSig.Get()
	h.rev.Get()
	return core.Style{
		FlexGrow:     1,
		CornerRadius: 20,
		Overflow:     core.Hidden,
		Background:   colGlassBase,
		Gradients: []core.Gradient{
			// 玻璃底光：上亮下暗
			{Kind: core.GradientLinear, Angle: 170, Stops: []core.ColorStop{
				{Color: colGlassTop, At: core.Pct(0)},
				{Color: colGlassTop, At: core.Pct(24)},
				{Color: colGlassBottom, At: core.Pct(100)},
			}},
			// 液体色斑：四角各一团，柔和晕开
			glassBlob(104, -8, colGlassBlobA, colGlassBlobA0, 60),
			glassBlob(-4, 108, colGlassBlobB, colGlassBlobB0, 58),
			glassBlob(108, 112, colGlassBlobC, colGlassBlobC0, 62),
			glassBlob(-6, -6, colGlassBlobD, colGlassBlobD0, 46),
			// 顶部玻璃高光
			{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{
				{Color: colGlassRim, At: core.Pct(0)},
				{Color: core.RGBA(0xFFFFFF, 0), At: core.Pct(16)},
			}},
		},
		GlassEffect: colGlassEffect,
		Shadows: []core.BoxShadow{
			ui.Shadow(0, 22, 44, -14, colGlassShadow),
			ui.Shadow(0, 6, 14, -6, colGlassShadow),
			ui.Shadow(0, 2, 30, -2, colGlassHalo), // 冷色光晕：玻璃外缘的泛光
			{Offset: core.Point{X: 0, Y: 1}, Blur: core.Points(0), Spread: core.Points(1), Color: colGlassRim, Inset: true},
			{Offset: core.Point{X: 0, Y: -1}, Blur: core.Points(0), Spread: core.Points(1), Color: colGlassRimLow, Inset: true},
		},
		// 从浮标贴着的那一角「长出来」
		TransformOrigin: core.ObjectPosition{
			X: core.PositionAxis{Offset: core.Pct(float32(h.originX))},
			Y: core.PositionAxis{Offset: core.Pct(float32(h.originY))},
		},
		Opacity:   core.Alpha(float32(h.panelFade)),
		Transform: core.Transform{Scale: float32(h.panelScale)},
	}
}

// panelSheen 展开时斜扫过玻璃表面的一道高光：由 sheenVal 驱动的横向位移与淡入淡出。
func panelSheen() core.Node {
	return core.View{
		Style: core.Style{
			Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
			PointerEvents: core.PointerEventsNone, Overflow: core.Hidden,
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					h.rev.Get()
					p := h.sheenVal
					op := 0.0
					switch {
					case p <= 0 || p >= 1:
					case p < 0.12:
						op = p / 0.12
					case p <= 0.72:
						op = 1
					default:
						op = (1 - p) / 0.28
					}
					return core.Style{
						Position: core.Absolute, Top: core.Pt(-140), Bottom: core.Pt(-140), Width: core.Pt(110),
						PointerEvents: core.PointerEventsNone,
						Transform:     core.Transform{Rotate: -18, TranslateX: core.Points(-260 + 820*p)},
						Opacity:       core.Alpha(float32(op)),
						Gradients: []core.Gradient{
							core.LinearGradient(90,
								core.RGBA(0xDCEBFF, 0), core.RGBA(0xE8F4FF, 0.55), core.RGBA(0xDCEBFF, 0)),
						},
					}
				},
			},
		},
	}
}

// ---------- 主面板（展开态） ----------

// PanelView 408×630 透明窗口：卡片 360×582 居中 + 阴影边 24。
func PanelView(cx *core.Scope) core.Node {
	// 面板允许拖边改大小（和旧版一样）：只限最小值，不能最大化。
	desktop.SetWindowConstraints(cx, desktop.WindowConstraints{
		MinWidth: 300 + 2*shadowPad, MinHeight: 260 + 2*shadowPad, NoMaximize: true,
	})
	// 键盘：↑↓ 选、Esc 收起 / 取消收集。
	//
	// ↑↓ 用 KeyAlways + FocusWithin(搜索框)：搜索框有焦点时也能选条目（默认 KeyAuto 会让
	// 输入框把方向键吃掉）；收集卡里搜索框不在，这两条就失效，回到 KeyAuto —— 多行文本框
	// 里的方向键还是它自己的。Enter 走搜索框的 OnSubmit（见 searchRow）。
	arrowOpts := core.KeyOptions{When: core.KeyAlways, FocusWithin: h.searchRef, Repeat: true}
	cx.OnKeyWith("up", arrowOpts, func() { h.moveVertical(-1) })
	cx.OnKeyWith("down", arrowOpts, func() { h.moveVertical(1) })
	cx.OnKey("up", func() { h.moveVertical(-1) })
	cx.OnKey("down", func() { h.moveVertical(1) })
	// 卡片式（两列）里的左右换列；列表模式不响应 ←→
	cx.OnKey("left", func() {
		if h.cardView {
			h.moveActive(-1)
		}
	})
	cx.OnKey("right", func() {
		if h.cardView {
			h.moveActive(1)
		}
	})
	cx.OnKey("enter", func() {
		if !h.collecting {
			h.insertActive()
		}
	})
	cx.OnKey("escape", func() {
		if h.themeOpen { // 主题下拉开着：Esc 先只收下拉
			h.themeOpen = false
			h.touch()
			return
		}
		if h.collecting {
			if h.catOpen { // 分类下拉开着：Esc 先只收下拉，不把整张卡丢掉
				h.catOpen = false
				h.touch()
				return
			}
			h.discardCollect()
		} else {
			h.collapsePanel()
		}
	})

	return core.View{
		Style: core.Style{FlexGrow: 1, Padding: core.All(shadowPad)},
		Children: []core.Node{
			core.View{
				StyleFunc: glassCardStyle,
				Children: []core.Node{
					panelSheen(),
					core.View{
						Style: core.Style{FlexGrow: 1, Direction: core.Row},
						Children: []core.Node{
							// 整个窗口内容留 5px 内边距：列表选中/hover 的底色、页脚文字都不贴卡片边缘
							core.View{
								Style: core.Style{FlexGrow: 1, Padding: core.All(5)},
								Children: []core.Node{
									// 只在「收集卡 ↔ 主面板」和「主题切换」时重建。
									// 不能读 h.rev：core.Dynamic 重跑会 clear 整个 region 重新挂载，
									// 那样每敲一个字搜索框都要重建一次、焦点直接丢。
									core.Dynamic(func(cx *core.Scope) core.Node {
										h.themeSig.Get()
										if h.collectingSig.Get() {
											return collectContent(cx)
										}
										return panelContent(cx)
									}),
								},
							},
							panelRightHandle(cx),
						},
					},
					panelBottomHandle(cx),
				},
			},
		},
	}
}

// panelRightHandle / panelBottomHandle：透明 panel 没有系统边框，
// 这两个极细命中带提供可预期的拖边缩放，拖动中即时改变窗口尺寸，
// 松手后把 userW/userH 去抖写回 hud.json，下次展开沿用用户尺寸。
func panelRightHandle(cx *core.Scope) core.Node {
	startW, startH := 0, 0
	return ui.ResizeHandle{
		Axis:           base.Horizontal,
		Edge:           base.HandleTrailing,
		Thickness:      core.Points(6),
		ThumbStyle:     ui.HandleThumb(cx),
		ThumbStyleFunc: ui.HandleThumbColor(cx),
		OnDragStart: func() {
			if h.panelWin == nil {
				return
			}
			fr := h.panelWin.Frame()
			startW, startH = int(fr.Width), int(fr.Height)
		},
		OnDragMove: func(d core.Points) { h.resizePanel(startW+int(d), startH) },
		OnDragEnd: func(d core.Points) {
			h.resizePanel(startW+int(d), startH)
			h.scheduleLayoutSave(300 * time.Millisecond)
		},
	}
}

func panelBottomHandle(cx *core.Scope) core.Node {
	startW, startH := 0, 0
	return ui.ResizeHandle{
		Axis:           base.Vertical,
		Edge:           base.HandleTrailing,
		Thickness:      core.Points(6),
		ThumbStyle:     ui.HandleThumb(cx),
		ThumbStyleFunc: ui.HandleThumbColor(cx),
		OnDragStart: func() {
			if h.panelWin == nil {
				return
			}
			fr := h.panelWin.Frame()
			startW, startH = int(fr.Width), int(fr.Height)
		},
		OnDragMove: func(d core.Points) { h.resizePanel(startW, startH+int(d)) },
		OnDragEnd: func(d core.Points) {
			h.resizePanel(startW, startH+int(d))
			h.scheduleLayoutSave(300 * time.Millisecond)
		},
	}
}

func panelContent(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, Direction: core.Column},
		Children: []core.Node{
			headerRow(),
			// 快捷键失败横幅：只有「有失败 ↔ 没有」切换时才重建（Show 的 When 走 memo，不是每次 touch 都重建）
			core.Show{When: func() bool { h.rev.Get(); return len(hotkeyFailures) > 0 }, Then: hotkeyBanner},
			// 插入失败横幅：仅失败期间短暂展示
			core.Show{When: func() bool { h.rev.Get(); return h.insertErr != "" }, Then: insertErrBanner},
			searchRow(),
			// 分类胶囊：cats / catFilter 变了才重建（chipsSig），不跟每次 touch 走
			core.Dynamic(func(cx *core.Scope) core.Node { h.chipsSig.Get(); return chipsRow(cx) }),
			// 列表 ↔ 卡片：只在切换展示（viewSig）时重建；滚动位置在切换时归零是可接受的
			core.Dynamic(func(cx *core.Scope) core.Node {
				h.viewSig.Get()
				if h.cardView {
					return cardListNode()
				}
				return listNode()
			}),
			footerRow(),
		},
	}
}

// headerRow 标题行：小笔记本图标 + 「提示词浮窗」 + 主题色按钮 + 保持打开（图钉）按钮。
// 按住这一行可拖动整个面板窗口（OnPan → headerPan）。
func headerRow() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 12, Right: 14, Bottom: 6, Left: 14}},
		OnPan: h.headerPan,
		Children: []core.Node{
			core.Icon{SVG: svgNotebook, Style: core.Style{FontSize: 14, Color: colText}},
			core.Text{
				ContentFunc: func() string { h.rev.Get(); return L("提示词浮窗", "Prompt Helper") },
				Style:       core.Style{FlexGrow: 1, FontSize: 12, FontWeight: core.FontWeightBold, Color: colText},
			},
			themePicker(),
			keepOpenButton(),
		},
	}
}

// tinyTip 图标按钮的小提示（普通 tooltip 样式，不走列表正文那套入场动画）。
func tinyTip(text func() string) core.Node {
	return core.View{
		Style: core.Style{
			Padding: core.Symmetric(4, 8), CornerRadius: 8,
			Background: colSurface, BorderWidth: 1, BorderColor: colBorder,
			Shadows: []core.BoxShadow{ui.Shadow(0, 4, 12, -4, colGlassShadow)},
		},
		Children: []core.Node{
			core.Text{ContentFunc: text, Style: core.Style{FontSize: 11, Color: colText}},
		},
	}
}

// iconButtonStyle 标题行上 26×26 的图标按钮底（激活态用浅强调底色）。
func iconButtonStyle(active bool) core.Style {
	s := core.Style{
		Width: core.Pt(26), Height: core.Pt(26),
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		CornerRadius: 7,
		Hover:        &core.Style{Background: colHover},
	}
	if active {
		s.Background = colAccentSoft
	}
	return s
}

// keepOpenButton 「保持打开」：图钉图标按钮（激活 = 面板常开、鼠标移开也不收起）。
func keepOpenButton() core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			return iconButtonStyle(h.keepOpen)
		},
		Tooltip: tinyTip(func() string {
			h.rev.Get()
			if h.keepOpen {
				return L("取消保持", "Stop keeping")
			}
			return L("保持打开", "Keep open")
		}),
		OnPress: func(core.PressEvent) { h.keepOpen = !h.keepOpen; h.touch() },
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					h.rev.Get()
					if h.keepOpen {
						return svgPinOn
					}
					return svgPin
				},
				StyleFunc: func() core.Style {
					h.rev.Get()
					if h.keepOpen {
						return core.Style{FontSize: 13, Color: colAccent}
					}
					return core.Style{FontSize: 13, Color: colMuted}
				},
			},
		},
	}
}

// themePicker 标题行上的主题色选择：调色板图标按钮 + 下拉（跟随主程序 + 主程序 10 个主题）。
func themePicker() core.Node {
	return core.View{
		Tooltip: tinyTip(func() string { h.rev.Get(); return L("主题色", "Theme color") }),
		Children: []core.Node{
			ui.Popover{
				Open: func() bool { h.rev.Get(); return h.themeOpen },
				OnOpenChange: func(open bool, reason base.Reason) {
					dbg("themePicker open=%v reason=%v", open, reason)
					if h.themeOpen == open {
						return
					}
					h.themeOpen = open
					h.touch()
				},
				Placement: core.PlaceBottom,
				Align:     core.AlignEnd,
				Trigger: ui.Button{
					Variant:   ui.ButtonGhost,
					Icon:      func() *core.SVG { return svgPalette },
					LabelFunc: func() string { h.rev.Get(); return L("主题色", "Theme color") },
					Size:      ui.SizeSmall,
					Side:      26,
					IconSize:  15,
				},
				Style: core.Style{
					Background:   colSurface,
					Padding:      core.All(6),
					Gap:          2,
					MinWidth:     core.Pt(180),
					MaxWidth:     core.Pt(260),
					BorderWidth:  1,
					BorderColor:  colBorder,
					CornerRadius: 10,
				},
				Children: []core.Node{themeOptionsColumn()},
			},
		},
	}
}

// themeOptionsColumn 主题色下拉的内容：跟随主程序 + 10 个主题（色点 + 名称 + 选中勾）。
func themeOptionsColumn() core.Node {
	rows := []core.Node{themeOption("", func() themeSpec { return followThemeSpec() })}
	for _, t := range helperThemes {
		tt := t
		rows = append(rows, themeOption(tt.id, func() themeSpec { return tt }))
	}
	return core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: rows}
}

// themeOptionSelected 当前 hud.json 选的是不是这一项（id="" 表示「跟随主程序」）。
func themeOptionSelected(id string) bool {
	cur := snapshotCfg().Theme
	if id == "" {
		return !validThemeChoice(cur)
	}
	return cur == id
}

func validThemeChoice(id string) bool {
	_, ok := themeByID(id)
	return ok
}

// followThemeSpec 「跟随主程序」那一行的小色点：用主程序当前主题的主色。
func followThemeSpec() themeSpec {
	t, ok := themeByID(followThemeID())
	if !ok {
		t, _ = themeByID("mech-gray")
	}
	return t
}

// themeOption 下拉里的一行：色点 + 主题名，当前选中的带勾；点一下换成它。
// 选中态与色点都在闭包里按当前 hud.json 现算（读 rev 重画），不依赖整棵重建。
func themeOption(id string, spec func() themeSpec) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(5, 8), CornerRadius: 7,
				Hover: &core.Style{Background: colHover}}
			if themeOptionSelected(id) {
				s.Background = colAccentSoft
			}
			return s
		},
		OnPress: func(core.PressEvent) { h.chooseTheme(id) },
		Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				h.rev.Get()
				return core.Style{Width: core.Pt(13), Height: core.Pt(13), CornerRadius: 999, Background: core.RGB(spec().accent), BorderWidth: 1, BorderColor: colBorder}
			}},
			core.Text{
				ContentFunc: func() string {
					h.rev.Get()
					if id == "" {
						return L("跟随主程序", "Follow app theme")
					}
					return themeTitle(spec())
				},
				Style: core.Style{FlexGrow: 1, FontSize: 11.5, Color: colText},
			},
			core.Show{
				When: func() bool { h.rev.Get(); return themeOptionSelected(id) },
				Then: func(cx *core.Scope) core.Node {
					return core.Icon{SVG: svgCheck, Style: core.Style{FontSize: 12, Color: colAccent}}
				},
			},
		},
	}
}

// hotkeyBanner 全局快捷键注册失败时的一行提示（按当前语言现拼）。
func hotkeyBanner(cx *core.Scope) core.Node {
	msg := hotkeyFailureText(hotkeyFailures)
	if msg == "" {
		return core.View{}
	}
	return core.View{
		Style: core.Style{Padding: core.Symmetric(2, 14)},
		Children: []core.Node{
			core.Text{ContentFunc: func() string {
				h.rev.Get()
				return L("快捷键没生效：", "Hotkey not active: ") + hotkeyFailureText(hotkeyFailures)
			}, Style: core.Style{FontSize: 10.5, Color: colWarning}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
		},
	}
}

// insertErrBanner 插入失败时的一行提示（剪贴板含无法备份的格式）。
func insertErrBanner(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{Padding: core.Symmetric(2, 14)},
		Children: []core.Node{
			core.Text{ContentFunc: func() string {
				h.rev.Get()
				return h.insertErr
			}, Style: core.Style{FontSize: 10.5, Color: colWarning}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
		},
	}
}

// searchRow 搜索框 + 「新增提示词」主按钮。
func searchRow() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 6, Right: 14, Bottom: 8, Left: 14}},
		Children: []core.Node{
			ui.Input{
				Ref: h.searchRef,
				Value: func() string {
					h.rev.Get()
					return h.query
				},
				OnChange: func(v string) {
					h.query = v
					h.refilter()
					h.touch()
				},
				OnSubmit: func(string) {
					if !h.collecting {
						h.insertActive()
					}
				},
				PlaceholderFunc: func() string { h.rev.Get(); return L("搜索提示词…", "Search prompts…") },
				Style:           core.Style{FlexGrow: 1, Height: core.Pt(30), FontSize: 12},
			},
			viewToggleButton(),
			core.View{
				Style: core.Style{
					Padding: core.Symmetric(5, 12), CornerRadius: 8,
					Background: colAccent, Hover: &core.Style{Background: colAccentHover},
				},
				OnPress: func(core.PressEvent) { h.startAdd() },
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { h.rev.Get(); return L("新增提示词", "New prompt") },
						Style:       core.Style{FontSize: 11.5, Color: colOnAccent},
					},
				},
			},
		},
	}
}

// viewToggleButton 搜索行右侧的「列表 ↔ 卡片」切换图标按钮。
func viewToggleButton() core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			return core.Style{
				Width: core.Pt(26), Height: core.Pt(30), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				CornerRadius: 8, BorderWidth: 1, BorderColor: colBorder, Background: colSurface,
				Hover: &core.Style{Background: colHover},
			}
		},
		Tooltip: tinyTip(func() string {
			h.rev.Get()
			if h.cardView {
				return L("切换为列表视图", "Switch to list view")
			}
			return L("切换为卡片视图", "Switch to card view")
		}),
		OnPress: func(core.PressEvent) { h.toggleCardView() },
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					h.rev.Get()
					if h.cardView {
						return svgList
					}
					return svgGrid
				},
				Style: core.Style{FontSize: 14, Color: colText},
			},
		},
	}
}

// displayCategory 仅翻译程序内置的空分类哨兵；用户自定义分类名属于数据，保持原样。
func displayCategory(cat string) string {
	if cat == "未分类" {
		return L("未分类", "Uncategorized")
	}
	return cat
}

// chipsRow 分类胶囊：全部 + 各分类。
func chipsRow(cx *core.Scope) core.Node {
	children := []core.Node{chip(L("全部", "All"), "")}
	for _, cat := range h.cats {
		children = append(children, chip(displayCategory(cat), cat))
	}
	return core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 0, Right: 14, Bottom: 8, Left: 14}},
		Children: children,
	}
}

func chip(label, val string) core.Node {
	active := func() bool { return h.catFilter == val }
	st := func() core.Style {
		s := core.Style{Padding: core.Symmetric(3, 12), CornerRadius: 999, FontSize: 11}
		if active() {
			s.Background = colAccent
			s.Hover = &core.Style{Background: colAccentHover}
		} else {
			s.Background = colHover
			s.Hover = &core.Style{Background: colBorder}
		}
		return s
	}
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			return st()
		},
		OnPress: func(core.PressEvent) {
			if h.catFilter == val {
				return
			}
			h.catFilter = val
			h.active = 0
			h.refilter()
			h.touch()
		},
		Children: []core.Node{
			core.Text{
				Content: label,
				StyleFunc: func() core.Style {
					h.rev.Get()
					if active() {
						return core.Style{FontSize: 11, Color: colOnAccent}
					}
					return core.Style{FontSize: 11, Color: colText}
				},
			},
		},
	}
}

// listNode 虚拟列表：序号 + 标题 + 分类 badge + 图钉。
//
// 这棵树必须常驻：core.List 按 Count() 的读取自己更新行。不能包在 Dynamic 里 ——
// Dynamic 每重跑一次就 clear 整个 region 重新挂载，列表的滚动位置每次都会归零。
func listNode() core.Node {
	return core.List{
		Ref:   h.listRef,
		Style: core.Style{FlexGrow: 1},
		Count: func() int { h.rev.Get(); return len(h.visible) },
		Empty: core.View{
			Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)},
			Children: []core.Node{
				core.Text{ContentFunc: func() string { h.rev.Get(); return L("没有符合条件的提示词", "No matching prompts") }, Style: core.Style{FontSize: 11.5, Color: colMuted}},
			},
		},
		Key: func(i int) any {
			if i >= 0 && i < len(h.visible) {
				return h.visible[i].ID
			}
			return i
		},
		EstimatedSize: 59,
		Separator: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Height: core.Pt(1), Background: colBorderSoft}}
		},
		Row: func(cx *core.Scope, r core.ListRow) core.Node {
			idx := func() int { return r.Index() }
			row := core.View{
				StyleFunc: func() core.Style {
					h.rev.Get()
					s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter}
					i := idx()
					switch {
					case i == h.active: // 键盘选中优先于 hover：↑↓ 移到鼠标停着的那行也看得出选中
						s.Background = colAccentSoft
					case i == h.hoverRow:
						s.Background = colHover
					}
					return s
				},
				OnMouseEnter: func(core.MouseEvent) {
					if h.hoverRow != idx() {
						h.hoverRow = idx()
						h.touch()
					}
				},
				OnMouseLeave: func(core.MouseEvent) {
					if h.hoverRow == idx() {
						h.hoverRow = -1
						h.touch()
					}
				},
				Children: []core.Node{
					// 主体（序号 + 标题 + 分类）：点一下 = 插入该提示词；鼠标停一会儿显示正文
					core.View{
						Tooltip: rowTooltip(idx),
						Style: core.Style{
							FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
							Padding: core.Symmetric(14, 10),
						},
						// 悬停 / 键盘聚焦时驱动正文 tip 的入场动画（延迟与 tooltip 的 500ms 对齐）
						OnMouseEnter: func(core.MouseEvent) { h.tipEnter() },
						OnMouseLeave: func(core.MouseEvent) { h.tipLeave() },
						OnFocus:      func() { h.tipEnter() },
						OnBlur:       func() { h.tipLeave() },
						OnPress: func(core.PressEvent) {
							i := idx()
							if i >= 0 && i < len(h.visible) {
								h.insertPrompt(h.visible[i])
							}
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { h.rev.Get(); return fmt.Sprintf("%d", idx()+1) },
								Style:       core.Style{Width: core.Pt(16), FontSize: 10.5, Color: colMuted, LineHeight: 2},
							},
							core.Text{
								ContentFunc: func() string {
									h.rev.Get()
									if i := idx(); i >= 0 && i < len(h.visible) {
										return h.visible[i].Title
									}
									return ""
								},
								Style: core.Style{FlexGrow: 1, FontSize: 12, Color: colText}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
							},
							core.Text{
								ContentFunc: func() string {
									h.rev.Get()
									if i := idx(); i >= 0 && i < len(h.visible) {
										return displayCategory(categoryOf(h.visible[i]))
									}
									return ""
								},
								Style: core.Style{FontSize: 10.5, Color: colMuted, Background: colHover, Padding: core.Symmetric(1, 7), CornerRadius: 999},
							},
						},
					},
					// 置顶图钉
					core.View{
						StyleFunc: func() core.Style {
							h.rev.Get()
							return core.Style{
								Width: core.Pt(28), Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
								CornerRadius: 7,
							}
						},
						OnPress: func(core.PressEvent) {
							i := idx()
							if i >= 0 && i < len(h.visible) {
								h.togglePin(h.visible[i])
							}
						},
						Children: []core.Node{
							core.Icon{
								SVGFunc: func() *core.SVG {
									h.rev.Get()
									i := idx()
									if i >= 0 && i < len(h.visible) && h.pinnedOf(h.visible[i]) {
										return svgPinOn
									}
									return svgPin
								},
								StyleFunc: func() core.Style {
									h.rev.Get()
									c := colMuted
									if i := idx(); i >= 0 && i < len(h.visible) && h.pinnedOf(h.visible[i]) {
										c = colText
									}
									return core.Style{FontSize: 13.5, Color: c}
								},
							},
						},
					},
				},
			}
			return row
		},
	}
}

// cardListNode 卡片式列表：两列网格，每行两张卡（仍用虚拟列表，滚动 / 回收照旧）。
func cardListNode() core.Node {
	return core.List{
		Ref:   h.listRef,
		Style: core.Style{FlexGrow: 1},
		Count: func() int { h.rev.Get(); return cardRows(len(h.visible)) },
		Empty: core.View{
			Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)},
			Children: []core.Node{
				core.Text{ContentFunc: func() string { h.rev.Get(); return L("没有符合条件的提示词", "No matching prompts") }, Style: core.Style{FontSize: 11.5, Color: colMuted}},
			},
		},
		Key: func(i int) any {
			if i < 0 || i*2 >= len(h.visible) {
				return i
			}
			k := h.visible[i*2].ID
			if i*2+1 < len(h.visible) {
				k += "|" + h.visible[i*2+1].ID
			}
			return k
		},
		EstimatedSize: 88,
		Separator: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Height: core.Pt(8)}}
		},
		Row: func(cx *core.Scope, r core.ListRow) core.Node {
			return core.View{
				Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(0, 14)},
				Children: []core.Node{
					promptCard(func() int { return r.Index() * 2 }),
					promptCard(func() int { return r.Index()*2 + 1 }),
				},
			}
		},
	}
}

// cardRows 卡片模式下虚拟列表的行数（两列）。
func cardRows(n int) int { return (n + 1) / 2 }

// cardProgress 第 i 张卡的入场进度：整组 cardProg 0→1，每张按序号错开（最多错开 8 个身位）。
func cardProgress(i int) float64 {
	off := math.Min(float64(i), 8) * 0.05
	if off >= 1 {
		return 1
	}
	return clamp01((h.cardProg - off) / (1 - off))
}

// promptCard 一张提示词卡片：标题 + 分类；悬停抬起（上浮、微放大、阴影加深），点一下插入。
func promptCard(idx func() int) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			i := idx()
			if i < 0 || i >= len(h.visible) {
				// 占位：一行里只有左半边有卡时，右半边留空但同宽
				return core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}
			}
			p := cardProgress(i)
			hover := 0.0
			if h.cardHover == i {
				hover = clamp01(h.cardHoverProg)
			}
			s := core.Style{
				FlexGrow: 1, FlexBasis: core.Pt(0),
				Direction: core.Column, Gap: 6,
				MinHeight:    core.Pt(70),
				Padding:      core.Symmetric(9, 10),
				CornerRadius: 12,
				BorderWidth:  1, BorderColor: colBorder,
				Background: colSurface,
				Gradients: []core.Gradient{
					// 顶部高光 → 透明：卡片看上去有一层「抬起来的」立体面
					{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{
						{Color: colCardHi, At: core.Pct(0)},
						{Color: core.RGBA(0xFFFFFF, 0), At: core.Pct(46)},
					}},
				},
				Shadows: []core.BoxShadow{
					ui.Shadow(0, core.Points(3+7*hover), core.Points(8+12*hover), -4, colGlassShadow),
					ui.Shadow(0, core.Points(1+2*hover), core.Points(2+4*hover), -1, colGlassShadow),
				},
				// 入场：从下方浮起淡入；悬停：上浮 3pt、放大 1.025
				Opacity:   core.Alpha(float32(p)),
				Transform: core.Transform{Scale: float32(1 + 0.025*hover), TranslateY: core.Points((1-p)*14 - 3*hover)},
			}
			if h.active == i {
				s.BorderColor = colAccent
				s.Background = colAccentSoft
			} else if hover > 0.02 {
				s.BorderColor = colAccent
			}
			return s
		},
		OnMouseEnter: func(core.MouseEvent) { h.cardHoverEnter(idx()) },
		OnMouseLeave: func(core.MouseEvent) { h.cardHoverLeave(idx()) },
		OnPress: func(core.PressEvent) {
			i := idx()
			if i >= 0 && i < len(h.visible) {
				h.insertPrompt(h.visible[i])
			}
		},
		Tooltip: rowTooltip(idx),
		Children: []core.Node{
			// 顶部一行：标题（占满剩余宽度）+ 右上角置顶图钉（小图标 21×21）
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 4},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							h.rev.Get()
							if i := idx(); i >= 0 && i < len(h.visible) {
								return h.visible[i].Title
							}
							return ""
						},
						Style:    core.Style{FlexGrow: 1, FontSize: 12, Color: colText},
						MaxLines: 2, EllipsizeMode: core.EllipsizeTail,
					},
					// 置顶：与列表行的图钉同一动作
					core.View{
						Style: core.Style{
							Width: core.Pt(21), Height: core.Pt(21),
							AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
							CornerRadius: 6, Hover: &core.Style{Background: colHover},
						},
						OnPress: func(core.PressEvent) {
							if i := idx(); i >= 0 && i < len(h.visible) {
								h.togglePin(h.visible[i])
							}
						},
						Children: []core.Node{
							core.Icon{
								SVGFunc: func() *core.SVG {
									h.rev.Get()
									if i := idx(); i >= 0 && i < len(h.visible) && h.pinnedOf(h.visible[i]) {
										return svgPinOn
									}
									return svgPin
								},
								StyleFunc: func() core.Style {
									h.rev.Get()
									c := colMuted
									if i := idx(); i >= 0 && i < len(h.visible) && h.pinnedOf(h.visible[i]) {
										c = colText
									}
									return core.Style{FontSize: 12.5, Color: c}
								},
							},
						},
					},
				},
			},
			// 底部一行：分类标签（按内容宽，像列表那样的胶囊）+ 插入按钮（图标 + 文字）
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							h.rev.Get()
							if i := idx(); i >= 0 && i < len(h.visible) {
								return displayCategory(categoryOf(h.visible[i]))
							}
							return ""
						},
						Style: core.Style{FontSize: 10.5, Color: colMuted, Background: colHover, Padding: core.Symmetric(1, 7), CornerRadius: 999},
					},
					core.View{Style: core.Style{FlexGrow: 1}},
					// 插入：图标 + 文字的小按钮，把这条提示词插进上一个前台窗口（与点整张卡相同）
					core.View{
						Style: core.Style{
							Direction: core.Row, AlignItems: core.AlignCenter, Gap: 3,
							Padding: core.Symmetric(2, 6), CornerRadius: 6,
							Hover: &core.Style{Background: colHover},
						},
						OnPress: func(core.PressEvent) {
							if i := idx(); i >= 0 && i < len(h.visible) {
								h.insertPrompt(h.visible[i])
							}
						},
						Children: []core.Node{
							core.Icon{SVG: svgInsert, Style: core.Style{FontSize: 11.5, Color: colMuted}},
							core.Text{
								ContentFunc: func() string { h.rev.Get(); return L("插入", "Insert") },
								Style:       core.Style{FontSize: 10.5, Color: colMuted},
							},
						},
					},
				},
			},
		},
	}
}

// rowTooltip 鼠标停在行上时显示的正文。
//
// 显示的是「提示词管理里置顶的那个版本」的内容：LoadPrompts 对同一个 id 的多份版本
// 优先挑 frontmatter pinned: true 的那份（见 xinhelper.preferPromptVersion），
// 所以这里的 Body 不是简单取版本号最高的一份。
func rowTooltip(idx func() int) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			// 入场进度：0 = 还没入场（缩着、透明），1 = 完全展开；过冲时略超 1
			p := clamp01(h.tipProg)
			return core.Style{
				MaxWidth:     core.Pt(320),
				Padding:      core.Symmetric(10, 12),
				CornerRadius: 14,
				Overflow:     core.Hidden,
				Background:   colTipBase,
				Gradients: []core.Gradient{
					// 玻璃底光：上亮下暗
					{Kind: core.GradientLinear, Angle: 170, Stops: []core.ColorStop{
						{Color: colGlassTop, At: core.Pct(0)},
						{Color: colGlassTop, At: core.Pct(30)},
						{Color: colGlassBottom, At: core.Pct(100)},
					}},
					// 液体色斑（比面板卡片更集中，显得有体积）
					glassBlob(106, -14, colGlassBlobA, colGlassBlobA0, 62),
					glassBlob(-10, 114, colGlassBlobB, colGlassBlobB0, 60),
					glassBlob(112, 118, colGlassBlobC, colGlassBlobC0, 64),
					glassBlob(-8, -10, colGlassBlobD, colGlassBlobD0, 50),
					// 顶部玻璃高光
					{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{
						{Color: colGlassRim, At: core.Pct(0)},
						{Color: core.RGBA(0xFFFFFF, 0), At: core.Pct(20)},
					}},
				},
				GlassEffect: colGlassEffect,
				Shadows: []core.BoxShadow{
					ui.Shadow(0, 14, 30, -10, colGlassShadow),
					ui.Shadow(0, 4, 10, -4, colGlassShadow),
					ui.Shadow(0, 0, 20, -4, colGlassHalo), // 冷色光晕
					{Offset: core.Point{X: 0, Y: 1}, Blur: core.Points(0), Spread: core.Points(1), Color: colGlassRim, Inset: true},
					{Offset: core.Point{X: 0, Y: -1}, Blur: core.Points(0), Spread: core.Points(1), Color: colGlassRimLow, Inset: true},
				},
				// 入场：从下方 6pt 处微微浮起、放大淡入（easeOutBack 带一点过冲）
				Opacity:   core.Alpha(float32(p)),
				Transform: core.Transform{Scale: float32(0.86 + 0.14*p), TranslateY: core.Points(6 * (1 - p))},
			}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					h.rev.Get()
					if i := idx(); i >= 0 && i < len(h.visible) {
						return h.visible[i].Body
					}
					return ""
				},
				Style:    core.Style{FontSize: 11.5, Color: colText},
				MaxLines: 12, EllipsizeMode: core.EllipsizeTail,
			},
		},
	}
}

// footerRow 页脚：共 N 条 + 快捷键提示 + 「退出」。
func footerRow() core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Edges{Top: 8, Right: 14, Bottom: 12, Left: 14},
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					h.rev.Get()
					return promptCountText(len(h.visible))
				},
				Style: core.Style{FlexGrow: 1, FontSize: 10.5, Color: colMuted},
			},
			core.Text{
				ContentFunc: func() string {
					h.rev.Get()
					return L("↑↓ 选择 · Enter 插入 · Esc 收起", "↑↓ Select · Enter Insert · Esc Close")
				},
				Style: core.Style{FontSize: 10.5, Color: colMuted},
			},
			core.View{
				Style:   core.Style{Padding: core.Symmetric(2, 8), CornerRadius: 7, Hover: &core.Style{Background: colHover}},
				OnPress: func(core.PressEvent) { quitFromPanel() },
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { h.rev.Get(); return L("退出", "Quit") },
						Style:       core.Style{FontSize: 10.5, Color: colText},
					},
				},
			},
		},
	}
}

// ---------- 收集卡 / 添加卡 ----------

// categoryPicker 分类下拉：输入框旁一个小箭头，点开列出已有分类，选中即填回输入框；
// 输入框本身照旧可编辑——直接敲一个新分类名就是新增分类。
func categoryPicker() core.Node {
	return ui.Popover{
		Open: func() bool { h.rev.Get(); return h.catOpen },
		OnOpenChange: func(open bool, _ base.Reason) {
			if h.catOpen == open {
				return
			}
			h.catOpen = open
			h.touch()
		},
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		Trigger: ui.Button{
			Variant: ui.ButtonGhost,
			Icon:    func() *core.SVG { return svgChevronDown },
			LabelFunc: func() string {
				h.rev.Get()
				return L("选择已有分类", "Choose an existing category")
			},
			Size: ui.SizeSmall,
			Side: 30, // 和 30pt 高的输入框对齐
		},
		Style: core.Style{
			Background:   colSurface,
			Padding:      core.All(6),
			Gap:          2,
			MinWidth:     core.Pt(190),
			MaxWidth:     core.Pt(260),
			BorderWidth:  1,
			BorderColor:  colBorder,
			CornerRadius: 10,
		},
		Children: []core.Node{
			// 分类被别处改过（主程序里新增/改名）时，chipsSig 一变这里跟着重建
			core.Dynamic(func(cx *core.Scope) core.Node {
				h.chipsSig.Get()
				return categoryOptionsColumn()
			}),
		},
	}
}

// categoryOptionsColumn 下拉的内容：一行提示 + 已有分类。
func categoryOptionsColumn() core.Node {
	rows := []core.Node{
		core.Text{
			ContentFunc: func() string {
				h.rev.Get()
				return L("选已有分类，或直接输入新分类", "Pick one or type a new category")
			},
			Style: core.Style{FontSize: 10.5, Color: colMuted},
		},
	}
	for _, cat := range h.categoryOptions() {
		rows = append(rows, categoryOption(cat))
	}
	return core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: rows}
}

// categoryOption 下拉里的一行：点一下把分类填成它并收起下拉。
func categoryOption(cat string) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			h.rev.Get()
			s := core.Style{Padding: core.Symmetric(6, 10), CornerRadius: 6, Hover: &core.Style{Background: colHover}}
			if cat == h.cCategory {
				s.Background = colAccentSoft // 当前分类：淡 accent 底，一眼能认出来
			}
			return s
		},
		OnPress: func(core.PressEvent) {
			h.cCategory = cat
			h.catOpen = false
			h.touch()
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { h.rev.Get(); return displayCategory(cat) },
				StyleFunc: func() core.Style {
					h.rev.Get()
					c := colText
					if cat == h.cCategory {
						c = colAccent
					}
					return core.Style{FontSize: 12, Color: c}
				},
			},
		},
	}
}

func collectContent(cx *core.Scope) core.Node {
	label := func(zh, en string) core.Node {
		return core.Text{ContentFunc: func() string { h.rev.Get(); return L(zh, en) }, Style: core.Style{FontSize: 11, Color: colMuted}}
	}
	return core.View{
		Style: core.Style{FlexGrow: 1, Padding: core.All(16), Direction: core.Column, Gap: 5},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					h.rev.Get()
					if h.addMode {
						return L("添加提示词", "New prompt")
					}
					return L("加入提示词库", "Add to prompt library")
				},
				Style: core.Style{FontSize: 16, FontWeight: core.FontWeightBold, Color: colText},
			},
			label("标题", "Title"),
			ui.Input{
				Value:    func() string { h.rev.Get(); return h.cTitle },
				OnChange: func(v string) { h.cTitle = v; h.touch() },
				Style:    core.Style{Height: core.Pt(30), FontSize: 12},
			},
			label("分类", "Category"),
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.Input{
						Value:    func() string { h.rev.Get(); return h.cCategory },
						OnChange: func(v string) { h.cCategory = v; h.touch() },
						Style:    core.Style{FlexGrow: 1, Height: core.Pt(30), FontSize: 12},
					},
					categoryPicker(),
				},
			},
			label("标签", "Tags"),
			ui.Input{
				Value:           func() string { h.rev.Get(); return h.cTags },
				OnChange:        func(v string) { h.cTags = v; h.touch() },
				PlaceholderFunc: func() string { h.rev.Get(); return L("逗号分隔，可留空", "Comma-separated, optional") },
				Style:           core.Style{Height: core.Pt(30), FontSize: 12},
			},
			label("正文", "Body"),
			ui.Input{
				Multiline: true,
				Value:     func() string { h.rev.Get(); return h.cBody },
				OnChange:  func(v string) { h.cBody = v; h.touch() },
				Style:     core.Style{FlexGrow: 1, FontSize: 12},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: 8, JustifyContent: core.JustifyEnd, Padding: core.Edges{Top: 6}},
				Children: []core.Node{
					// 保存失败 / 正文为空时的提示（平时是空串，不占位）
					core.View{
						Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.Text{ContentFunc: func() string { h.rev.Get(); return h.cErr }, Style: core.Style{FontSize: 11, Color: colWarning}},
						},
					},
					core.View{
						Style:   core.Style{Padding: core.Symmetric(4, 12), CornerRadius: 8, Background: colHover, Hover: &core.Style{Background: colBorder}},
						OnPress: func(core.PressEvent) { h.discardCollect() },
						Children: []core.Node{
							core.Text{ContentFunc: func() string { h.rev.Get(); return L("取消", "Cancel") }, Style: core.Style{FontSize: 12, Color: colText}},
						},
					},
					core.View{
						Style:   core.Style{Padding: core.Symmetric(4, 14), CornerRadius: 8, Background: colAccent, Hover: &core.Style{Background: colAccentHover}},
						OnPress: func(core.PressEvent) { h.saveCollect() },
						Children: []core.Node{
							core.Text{ContentFunc: func() string { h.rev.Get(); return L("保存", "Save") }, Style: core.Style{FontSize: 12, Color: colOnAccent}},
						},
					},
				},
			},
		},
	}
}

// ---------- 划词工具条 ----------

// BarView 222×38 的小工具条：logo + 保存提示词 + 复制 + 关闭。
// 颜色是静态 Style，所以主题切换时（themeSig）整条重建一次。
func BarView(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		h.themeSig.Get()
		return barView()
	})
}

// barButtonStyle 工具条上「拟物」小按钮的底。
//
// 上浅下深的微渐变 + 1px 描边 + 顶部一道内高光 + 一点点外投影；悬停边框略深，
// 按下渐变倒置再叠一层内阴影 —— 看上去像真的凸起来 / 被按下去。
// w/h > 0 时按钮是固定尺寸（图标按钮），固定尺寸就不再加内边距。
func barButtonStyle(w, h int) core.Style {
	s := core.Style{
		Padding:        core.Symmetric(3, 9),
		CornerRadius:   7,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		BorderWidth:    1,
		BorderColor:    colBorder,
		Gradients:      []core.Gradient{core.LinearGradient(180, colBtnTop, colBtnBottom)},
		Shadows: []core.BoxShadow{
			ui.Shadow(0, 1, 2, 0, core.RGBA(0x000000, 0.08)),
			{Offset: core.Point{X: 0, Y: 1}, Blur: core.Points(1), Color: colBtnHi, Inset: true},
		},
		Hover: &core.Style{
			BorderColor: colBorderStrong,
			Gradients:   []core.Gradient{core.LinearGradient(180, colBtnTopHover, colBtnBottomHover)},
		},
		Active: &core.Style{
			Gradients: []core.Gradient{core.LinearGradient(180, colBtnBottomHover, colBtnTop)},
			Shadows: []core.BoxShadow{
				{Offset: core.Point{X: 0, Y: 1}, Blur: core.Points(2), Color: core.RGBA(0x000000, 0.16), Inset: true},
			},
		},
	}
	if w > 0 || h > 0 {
		s.Padding = core.Symmetric(0, 0)
	}
	if w > 0 {
		s.Width = core.Pt(core.Points(w))
	}
	if h > 0 {
		s.Height = core.Pt(core.Points(h))
	}
	return s
}

// barGrowBtnStyle 两个文字按钮（保存提示词 / 复制）用：FlexGrow 平分剩余宽度，
// 让整条内容左右撑满，右侧不留白。
func barGrowBtnStyle() core.Style {
	s := barButtonStyle(0, 0)
	s.FlexGrow = 1
	return s
}

// barBtn 工具条上的一个小按钮（拟物底 + 点击回调）。
func barBtn(style core.Style, onPress func(), children ...core.Node) core.Node {
	return core.View{
		Style:    style,
		OnPress:  func(core.PressEvent) { onPress() },
		Children: children,
	}
}

func barView() core.Node {
	return core.View{
		// 窗口比卡片大一圈：四周留 barPad 让阴影落在窗口内（不然会被窗口边缘裁掉）
		Style: core.Style{FlexGrow: 1, Padding: core.All(barPad)},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4,
					Padding:    core.Symmetric(0, 8),
					Background: colSurface, CornerRadius: 10,
					// 白色页面上要立得起来：一圈淡边框 + 两层柔和阴影
					BorderWidth: 1, BorderColor: colBarBorder,
					Shadows: []core.BoxShadow{
						ui.Shadow(0, 6, 18, -6, core.RGBA(0x000000, 0.22)),
						ui.Shadow(0, 1, 3, 0, core.RGBA(0x000000, 0.08)),
					},
				},
				Children: []core.Node{
					core.Image{Source: core.ImageSource{Data: iconPNG}, Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}},
					barBtn(barGrowBtnStyle(), func() { h.barSave() },
						core.Text{ContentFunc: func() string { h.rev.Get(); return L("保存提示词", "Save prompt") }, Style: core.Style{FontSize: 12, Color: colText}},
					),
					barBtn(barGrowBtnStyle(), func() { h.barCopy() },
						core.Text{ContentFunc: func() string { h.rev.Get(); return L("复制", "Copy") }, Style: core.Style{FontSize: 12, Color: colText}},
					),
					barBtn(barButtonStyle(26, 26), func() { h.barClose() },
						core.Icon{SVG: svgClose, Style: core.Style{FontSize: 11, Color: colMuted}},
					),
				},
			},
		},
	}
}

// promptCountText 页脚条数：英文分单复数，中文不分。
func promptCountText(n int) string {
	if helperEnglish.Load() {
		if n == 1 {
			return "1 prompt"
		}
		return fmt.Sprintf("%d prompts", n)
	}
	return fmt.Sprintf("共 %d 条", n)
}

// ---------- 浮标右键菜单（隐藏 / 常开 / 退出） ----------

// MenuView 浮标右键菜单窗口的内容。主题切换时整棵重建（直接拿当前色板的值）。
func MenuView(cx *core.Scope) core.Node {
	cx.OnKey("escape", func() { h.hideMenu() })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		h.themeSig.Get()
		return menuContent()
	})
}

func menuContent() core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, Padding: core.All(menuPad)},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					FlexGrow: 1, Direction: core.Column, Padding: core.All(6),
					CornerRadius: 12,
					Background:   colSurface, BorderWidth: 1, BorderColor: colBorder,
					Shadows: []core.BoxShadow{
						ui.Shadow(0, 12, 26, -8, colGlassShadow),
						ui.Shadow(0, 3, 8, -3, colGlassShadow),
					},
				},
				Children: []core.Node{
					menuItem(func() string { h.rev.Get(); return L("隐藏", "Hide") }, nil, h.menuHide),
					menuItem(func() string { h.rev.Get(); return L("常开", "Keep open") },
						func() bool { h.rev.Get(); return h.keepOpen }, h.menuToggleKeepOpen),
				},
			},
		},
	}
}

// menuItem 右键菜单的一行：勾选槽（常开用）+ 文字。
func menuItem(text func() string, checked func() bool, onSelect func()) core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
			Height: core.Pt(30), Padding: core.Symmetric(0, 8), CornerRadius: 7,
			Hover: &core.Style{Background: colHover},
		},
		OnPress: func(core.PressEvent) { onSelect() },
		Children: []core.Node{
			core.View{
				Style: core.Style{Width: core.Pt(14), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
				Children: []core.Node{
					core.Show{
						When: func() bool { h.rev.Get(); return checked != nil && checked() },
						Then: func(cx *core.Scope) core.Node {
							return core.Icon{SVG: svgCheck, Style: core.Style{FontSize: 12, Color: colAccent}}
						},
					},
				},
			},
			core.Text{ContentFunc: text, Style: core.Style{FlexGrow: 1, FontSize: 11.5, Color: colText}},
		},
	}
}
