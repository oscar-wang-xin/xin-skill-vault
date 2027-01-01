//go:build windows

package main

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"xinskillvault/internal/xinhelper"
)

// ---------- 主题色选择 ----------

// chooseTheme 选一个主题色（id="" 表示跟随主程序）：写 hud.json、立即换色板、收起下拉。
func (a *hud) chooseTheme(id string) {
	dbg("chooseTheme %q", id)
	a.themeOpen = false
	next, err := xinhelper.UpdateConfig(cfgPath, func(c *xinhelper.Config) { c.Theme = id })
	if err != nil {
		dbg("chooseTheme: %v", err)
	} else {
		storeCfg(next)
	}
	applyTheme(resolveTheme())
	a.touch()
}

// ---------- 列表 / 卡片 展示 ----------

// toggleCardView 搜索行右侧的切换按钮：列表 ↔ 卡片，并把选择写进 hud.json（下次启动沿用）。
func (a *hud) toggleCardView() {
	a.setCardView(!a.cardView)
	if next, err := xinhelper.UpdateConfig(cfgPath, func(c *xinhelper.Config) { c.CardView = a.cardView }); err != nil {
		dbg("persist cardView: %v", err)
	} else {
		storeCfg(next)
	}
}

// setCardView 切列表 / 卡片：结构信号变了列表子树重建；切到卡片时播入场动画。
func (a *hud) setCardView(v bool) {
	if a.cardView == v {
		return
	}
	a.cardView = v
	a.cardHover = -1
	a.stopCardHover()
	a.hoverRow = -1
	a.insertHover = -1
	if a.viewSig != nil {
		a.viewSig.Update(func(n int) int { return n + 1 })
	}
	if v {
		a.playCardIntro()
	}
	a.touch()
}

// playCardIntro 卡片入场：整组进度 0→1，每张卡按序号错开浮起淡入。
func (a *hud) playCardIntro() {
	if a.app == nil {
		return
	}
	a.cardProg = 0
	a.touch()
	if a.cardRun != nil {
		a.cardRun.Stop()
	}
	a.cardRun = a.app.Tween(0, 1, core.TimingConfig{Duration: animDur(420), Easing: easeOutCubic}, func(v float64) {
		a.cardProg = v
		a.touch()
	}, nil)
}

// cardHoverEnter / cardHoverLeave：鼠标停到某张卡上让它抬起来（上浮、微放大、阴影加深），
// 离开时平滑落回去（直接清零会「瞬跳掉下去」）。
func (a *hud) cardHoverEnter(i int) {
	if a.cardHover == i {
		if a.cardHoverProg < 0.999 { // 上次离开的回落动画还没走完：掉头升回来
			a.tweenCardHover(1, 120, nil)
		}
		return
	}
	a.cardHover = i
	a.tweenCardHover(1, 120, nil)
	a.touch()
}

func (a *hud) cardHoverLeave(i int) {
	if a.cardHover != i {
		return
	}
	a.tweenCardHover(0, 140, func(finished bool) {
		if a.cardHover == i && a.cardHoverProg <= 0.001 {
			a.cardHover = -1
		}
	})
}

// insertHoverEnter / insertHoverLeave：卡片上的「插入」按钮悬停态（背景高亮成主题色）。
func (a *hud) insertHoverEnter(i int) {
	if a.insertHover == i {
		return
	}
	a.insertHover = i
	a.touch()
}

func (a *hud) insertHoverLeave(i int) {
	if a.insertHover != i {
		return
	}
	a.insertHover = -1
	a.touch()
}

// tweenCardHover 把悬停进度从当前值缓动到 to（0 或 1）。
func (a *hud) tweenCardHover(to float64, ms int, done func(bool)) {
	if a.cardHoverRun != nil {
		a.cardHoverRun.Stop()
		a.cardHoverRun = nil
	}
	if a.app == nil {
		a.cardHoverProg = to
		if done != nil {
			done(true)
		}
		return
	}
	from := clamp01(a.cardHoverProg)
	if from == to {
		a.cardHoverProg = to
		if done != nil {
			done(true)
		}
		return
	}
	a.cardHoverRun = a.app.Tween(from, to, core.TimingConfig{Duration: animDur(ms), Easing: easeOutCubic}, func(v float64) {
		a.cardHoverProg = v
		a.touch()
	}, done)
}

func (a *hud) stopCardHover() {
	if a.cardHoverRun != nil {
		a.cardHoverRun.Stop()
		a.cardHoverRun = nil
	}
	a.cardHoverProg = 0
}

// ---------- 面板窗口拖动（标题行 OnPan） ----------

// headerPan 标题行按住拖动整个面板窗口。位置从 ev.ScreenPosition（屏幕坐标）算。
// 拖到的位置只记在内存（panelX/panelY + panelDragged）：本次运行有效，重启回到按浮标算的默认位置。
func (a *hud) headerPan(ev core.PanEvent) {
	if a.panelWin == nil {
		return
	}
	sx := int(math.Round(float64(ev.ScreenPosition.X)))
	sy := int(math.Round(float64(ev.ScreenPosition.Y)))
	switch ev.Phase {
	case core.GestureBegan:
		fr := a.panelWin.Frame()
		a.panelDragOffX, a.panelDragOffY = sx-int(fr.X), sy-int(fr.Y)
		dbg("panel drag begin at %.0f,%.0f off=%d,%d", fr.X, fr.Y, a.panelDragOffX, a.panelDragOffY)
	case core.GestureChanged:
		a.dragPanelTo(sx-a.panelDragOffX, sy-a.panelDragOffY)
	case core.GestureEnded, core.GestureCancelled:
		a.dragPanelTo(sx-a.panelDragOffX, sy-a.panelDragOffY)
		a.panelDragged = true
		// 拖到别处后鼠标稍微移开就会收起，很不好用：拖完自动打开「保持打开」
		a.keepOpen = true
		dbg("panel drag end -> %d,%d keepOpen=true", a.panelX, a.panelY)
	}
}

// dragPanelTo 把面板窗口挪到 (x,y)（窗口左上角，含阴影边），夹在当前显示器工作区里。
func (a *hud) dragPanelTo(x, y int) {
	w, hh := winPanelW, winPanelH
	if a.userResized {
		w, hh = a.userW, a.userH
	}
	wa := a.workAreaAt(x+w/2, y+hh/2)
	if w > wa.W {
		w = wa.W
	}
	if hh > wa.H {
		hh = wa.H
	}
	if x > wa.X+wa.W-w {
		x = wa.X + wa.W - w
	}
	if x < wa.X {
		x = wa.X
	}
	if y > wa.Y+wa.H-hh {
		y = wa.Y + wa.H - hh
	}
	if y < wa.Y {
		y = wa.Y
	}
	a.panelX, a.panelY = x, y
	a.panelWin.SetFrame(core.WindowFrame{
		X: core.Points(x), Y: core.Points(y),
		Width: core.Points(w), Height: core.Points(hh), Move: true,
	})
}

// draggedCardPos 这次运行里拖过的面板：回到上次拖到的位置（卡片左上角，夹回工作区）。
func (a *hud) draggedCardPos(cardW, cardH int) (int, int) {
	x, y := a.panelX+shadowPad, a.panelY+shadowPad
	wa := a.workAreaAt(x+cardW/2, y+cardH/2)
	if x+cardW > wa.X+wa.W {
		x = wa.X + wa.W - cardW
	}
	if x < wa.X {
		x = wa.X
	}
	if y+cardH > wa.Y+wa.H {
		y = wa.Y + wa.H - cardH
	}
	if y < wa.Y {
		y = wa.Y
	}
	return x, y
}

// ---------- 浮标右键菜单（隐藏 / 常开 / 退出） ----------

// iconContextMenu 浮标右键：在指针旁打开菜单。
func (a *hud) iconContextMenu(ev core.ContextMenuEvent) {
	if a.iconWin == nil || a.menuWin == nil {
		return
	}
	fr := a.iconWin.Frame()
	sx := int(math.Round(float64(fr.X) + float64(ev.Position.X)))
	sy := int(math.Round(float64(fr.Y) + float64(ev.Position.Y)))
	a.showMenuAt(sx, sy)
}

func (a *hud) showMenuAt(sx, sy int) {
	x, y := sx+2, sy+2
	wa := a.workAreaAt(sx, sy)
	if x+menuWinW > wa.X+wa.W {
		x = sx - menuWinW - 2
	}
	if y+menuWinH > wa.Y+wa.H {
		y = sy - menuWinH - 2
	}
	if x < wa.X {
		x = wa.X
	}
	if y < wa.Y {
		y = wa.Y
	}
	a.hoverArmed = false // 菜单开着时先别悬停展开
	a.hoverSince = time.Time{}
	a.menuOpen = true
	a.menuWin.SetFrame(core.WindowFrame{
		X: core.Points(x), Y: core.Points(y),
		Width: core.Points(menuWinW), Height: core.Points(menuWinH), Move: true,
	})
	a.touch()
	a.menuWin.Show()
	a.menuWin.Focus()
	dbg("icon menu at %d,%d", x, y)
}

// hideMenu 收起浮标右键菜单。
func (a *hud) hideMenu() {
	if a.menuWin == nil || !a.menuOpen {
		return
	}
	a.menuOpen = false
	a.menuWin.Hide()
	a.touch()
	dbg("icon menu hidden")
}

// menuTick 菜单开着时：前台窗口不再是菜单窗口（点了别处 / 切换了程序）= 收起菜单。
func (a *hud) menuTick() {
	if !a.menuOpen || a.menuWin == nil {
		return
	}
	nh, ok := a.menuWin.NativeHandle()
	if !ok {
		return
	}
	if nh.Handle != xinhelper.ForegroundWindow() {
		a.hideMenu()
	}
}

// menuHide 菜单「隐藏」：与主程序托盘「提示词浮窗」同一个开关（hud.json 的 hidden）。
func (a *hud) menuHide() {
	dbg("menu: hide")
	a.hideMenu()
	if !a.helperHidden {
		a.toggleHelperVisibility()
	}
}

// menuToggleKeepOpen 菜单「常开」：与面板右上角「保持打开」同一状态（keepOpen）。
// 面板收着时勾上就把它拉开并保持；取消时指针不在面板上，下一拍 tick 自己收起。
func (a *hud) menuToggleKeepOpen() {
	a.hideMenu()
	a.keepOpen = !a.keepOpen
	dbg("menu: keepOpen -> %v (open=%v)", a.keepOpen, a.open)
	if a.keepOpen && !a.open {
		a.expandPanel()
		return
	}
	a.touch()
}
