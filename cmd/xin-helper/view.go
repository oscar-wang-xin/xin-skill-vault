//go:build windows

package main

import (
	"fmt"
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

var svgChevronDown = core.MustParseSVG([]byte(iconChevronDownSVG))

// ---------- 配色：两套色板，跟着主程序 config.json 的 theme 走 ----------
//
//	浅色 = 主程序「机甲冷灰」（frontend/src/styles/base.css 的 mech-gray）
//	深色 = 主程序「夜色」（base.css 的 night）

var darkTheme bool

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
	colGlassBottom = core.RGBA(0xF2F6FC, 0.40)
	colGlassBlobA  = core.RGBA(0x5C9DFF, 0.80) // 右上：天蓝
	colGlassBlobA0 = core.RGBA(0x5C9DFF, 0)
	colGlassBlobB  = core.RGBA(0x46CFC0, 0.65) // 左下：青绿
	colGlassBlobB0 = core.RGBA(0x46CFC0, 0)
	colGlassBlobC  = core.RGBA(0xB28CFF, 0.62) // 右下：淡紫
	colGlassBlobC0 = core.RGBA(0xB28CFF, 0)
	colGlassBlobD  = core.RGBA(0xFFB48C, 0.50) // 左上：暖杏
	colGlassBlobD0 = core.RGBA(0xFFB48C, 0)
	colGlassRim    = core.RGBA(0xFFFFFF, 0.72) // 顶部边缘高光
	colGlassRimLow = core.RGBA(0xA9BBD4, 0.28) // 底部边缘暗光
	colGlassShadow = core.RGBA(0x16233A, 0.22) // 外阴影
	colGlassHalo   = core.RGBA(0x6FA8FF, 0.45) // 冷色光晕（外投影）
	// 浅色玻璃用 GlassClear：保色好（GlassRegular 会把浅底洗成近白）
	colGlassEffect = core.GlassClear
	// 悬停正文 tip 的玻璃底：比面板卡片实一点，防背后文字透上来影响阅读
	colTipBase = core.RGBA(0xFFFFFF, 0.70)
)

func setDarkTheme(dark bool) {
	if dark == darkTheme {
		return // 没变就不 bump themeSig（否则每次重读 config.json 都白重建一次面板：丢焦点、滚动归零）
	}
	darkTheme = dark
	if dark {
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
		colGlassBlobA = core.RGBA(0x3D7DFF, 0.36)
		colGlassBlobA0 = core.RGBA(0x3D7DFF, 0)
		colGlassBlobB = core.RGBA(0x1FB6A0, 0.24)
		colGlassBlobB0 = core.RGBA(0x1FB6A0, 0)
		colGlassBlobC = core.RGBA(0x8B5CF6, 0.28)
		colGlassBlobC0 = core.RGBA(0x8B5CF6, 0)
		colGlassBlobD = core.RGBA(0xFF9C6B, 0.16)
		colGlassBlobD0 = core.RGBA(0xFF9C6B, 0)
		colGlassRim = core.RGBA(0xFFFFFF, 0.18)
		colGlassRimLow = core.RGBA(0x000000, 0.32)
		colGlassShadow = core.RGBA(0x000000, 0.5)
		colGlassEffect = core.GlassRegular
		colGlassHalo = core.RGBA(0x4C8DFF, 0.34)
		colTipBase = core.RGBA(0x1E2229, 0.74)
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
		colGlassBottom = core.RGBA(0xF2F6FC, 0.40)
		colGlassBlobA = core.RGBA(0x5C9DFF, 0.80)
		colGlassBlobA0 = core.RGBA(0x5C9DFF, 0)
		colGlassBlobB = core.RGBA(0x46CFC0, 0.65)
		colGlassBlobB0 = core.RGBA(0x46CFC0, 0)
		colGlassBlobC = core.RGBA(0xB28CFF, 0.62)
		colGlassBlobC0 = core.RGBA(0xB28CFF, 0)
		colGlassBlobD = core.RGBA(0xFFB48C, 0.50)
		colGlassBlobD0 = core.RGBA(0xFFB48C, 0)
		colGlassRim = core.RGBA(0xFFFFFF, 0.72)
		colGlassRimLow = core.RGBA(0xA9BBD4, 0.28)
		colGlassShadow = core.RGBA(0x16233A, 0.22)
		colGlassEffect = core.GlassClear
		colGlassHalo = core.RGBA(0x6FA8FF, 0.45)
		colTipBase = core.RGBA(0xFFFFFF, 0.70)
	}
	if h.themeSig != nil {
		h.themeSig.Update(func(n int) int { return n + 1 })
	}
	if h.rev != nil {
		h.touch()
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
		OnPan: h.iconPan,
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
	cx.OnKeyWith("up", arrowOpts, func() { h.moveActive(-1) })
	cx.OnKeyWith("down", arrowOpts, func() { h.moveActive(1) })
	cx.OnKey("up", func() { h.moveActive(-1) })
	cx.OnKey("down", func() { h.moveActive(1) })
	cx.OnKey("enter", func() {
		if !h.collecting {
			h.insertActive()
		}
	})
	cx.OnKey("escape", func() {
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
			listNode(),
			footerRow(),
		},
	}
}

// headerRow 标题行：小笔记本图标 + 「提示词浮窗」 + 「保持打开 / 取消保持」。
func headerRow() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 12, Right: 14, Bottom: 6, Left: 14}},
		Children: []core.Node{
			core.Icon{SVG: svgNotebook, Style: core.Style{FontSize: 14, Color: colText}},
			core.Text{
				ContentFunc: func() string { h.rev.Get(); return L("提示词浮窗", "Prompt Helper") },
				Style:       core.Style{FlexGrow: 1, FontSize: 12, FontWeight: core.FontWeightBold, Color: colText},
			},
			core.View{
				Style: core.Style{
					Padding: core.Symmetric(3, 9), CornerRadius: 7,
					BorderWidth: 1, BorderColor: colBorder, Background: colSurface,
					Hover: &core.Style{Background: colHover},
				},
				OnPress: func(core.PressEvent) { h.keepOpen = !h.keepOpen; h.touch() },
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							h.rev.Get()
							if h.keepOpen {
								return L("取消保持", "Stop keeping")
							}
							return L("保持打开", "Keep open")
						},
						Style: core.Style{FontSize: 11, Color: colText},
					},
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
