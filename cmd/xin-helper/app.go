//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"xinskillvault/internal/config"
	"xinskillvault/internal/db"
	"xinskillvault/internal/xinhelper"
)

// ---------- 几何（points；与旧版 MyGo 的 DIP 口径一致） ----------

type rect struct{ X, Y, W, H int }

func (r rect) has(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

const (
	shadowPad    = 24 // 透明窗口四周给卡片阴影留的边
	iconSize     = 44
	panelWidth   = 360
	panelHeight  = 582 // 360 / 0.618 ≈ 582.5：黄金分割比例
	rocketWidth  = 222
	rocketHeight = 38
	// 划词工具条：卡片 222×38，窗口四周再留 barPad 给阴影和边框（和面板的 shadowPad 同理，
	// 阴影画在窗口内才不会被窗口边缘裁掉）
	barPad     = 12
	barWinW    = rocketWidth + 2*barPad
	barWinH    = rocketHeight + 2*barPad
	rocketLife = 5 * time.Second
	// 鼠标在浮标上要停留多久才自动展开（原 500ms 太短：鼠标路过或正准备按住拖动就展开了）
	hoverDwell = 1000 * time.Millisecond

	// 浮标右键菜单：卡片 150×72（两项各 30 高 + 上下内边距 6），窗口四周留 menuPad 给阴影
	menuCardW = 150
	menuCardH = 72
	menuPad   = 14
	menuWinW  = menuCardW + 2*menuPad
	menuWinH  = menuCardH + 2*menuPad

	// 窗口实际尺寸 = 卡片 + 四周的阴影边
	winIconW  = iconSize + 2*shadowPad
	winPanelW = panelWidth + 2*shadowPad
	winPanelH = panelHeight + 2*shadowPad
)

// ---------- 配置 / 路径 ----------

var (
	cfgMu       sync.Mutex
	curCfg      xinhelper.Config
	cfgPath     string
	mainCfgPath string // 主程序 config.json：浮窗的主题/语言跟随它
	promptsRoot string
	dbPath      string

	lastForeground atomic.Uintptr // 上一个不是本进程的前台窗口：插入前切回去
)

func snapshotCfg() xinhelper.Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return curCfg
}

func storeCfg(c xinhelper.Config) {
	cfgMu.Lock()
	curCfg = c
	cfgMu.Unlock()
}

// 一次全局快捷键注册失败：只存语言中立的数据（组合键 + 详情），给用户看的那句话
// 在渲染时按当前语言现拼；写进 hud-status.json 的也只有组合键。
type hotkeyFailure struct{ Combo, Detail string }

var hotkeyFailures []hotkeyFailure

// hotkeyFailureText 按当前界面语言把失败记录拼成面板上那一行提示（没失败就是空串）。
func hotkeyFailureText(fs []hotkeyFailure) string {
	if len(fs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fs))
	for _, f := range fs {
		if strings.TrimSpace(f.Detail) == "" {
			parts = append(parts, fmt.Sprintf(
				L("%s 没能注册（可能被别的程序占了）", "%s could not be registered (maybe taken by another app)"),
				f.Combo))
			continue
		}
		parts = append(parts, fmt.Sprintf(
			L("%s 没能注册（可能被别的程序占了）: %v", "%s could not be registered (maybe taken by another app): %v"),
			f.Combo, f.Detail))
	}
	return strings.Join(parts, L("；", "; "))
}

// hotkeyFailureCombos 失败记录里的组合键（语言中立，写 hud-status.json 用）。
func hotkeyFailureCombos(fs []hotkeyFailure) string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		if f.Combo != "" {
			out = append(out, f.Combo)
		}
	}
	return strings.Join(out, ", ")
}

func writeHelperStatus() {
	if cfgPath == "" {
		return
	}
	st := xinhelper.Status{HotkeyError: hotkeyFailureCombos(hotkeyFailures), Hidden: h.helperHidden}
	if err := xinhelper.SaveStatus(xinhelper.StatusPath(filepath.Dir(cfgPath)), st); err != nil {
		dbg("save hud-status: %v", err)
	}
}

// ---------- 状态 ----------

type hud struct {
	rev           *core.Signal[int]  // 版本号：任何要重画的状态都 touch() 一下
	themeSig      *core.Signal[int]  // 主题切换：重建面板（静态 Style 才会换上新色板）
	collectingSig *core.Signal[bool] // 收集卡 ↔ 主面板 的结构切换
	chipsSig      *core.Signal[int]  // 分类胶囊重建（cats / catFilter 变了）
	app           *core.Scope

	iconWin  *core.Window
	panelWin *core.Window
	barWin   *core.Window
	hkScope  *core.Scope // 热键注册的 owner scope：配置一变就 Dispose + 重建

	// 数据
	prompts []xinhelper.Prompt
	visible []xinhelper.Prompt
	cats    []string

	// 过滤
	query       string
	catFilter   string // "" = 全部
	active      int
	filterQuery string
	filterCat   string

	// 卡片
	open       bool
	collecting bool
	addMode    bool
	keepOpen   bool
	catOpen    bool // 分类下拉是否展开（收集卡 / 新增提示词卡共用）

	// 展开 / 收起动画（每帧由 Tween 写回这些数值并 touch 重画）
	panelScale float64 // 卡片缩放：0.22 ↔ 1
	panelFade  float64 // 卡片透明度：0 ↔ 1
	iconScale  float64 // 浮标缩放（展开时放大融化、收起后弹回）
	iconFade   float64 // 浮标透明度
	sheenVal   float64 // 展开时扫过玻璃的高光进度 0→1

	panelScaleRun *core.AnimationRun
	panelFadeRun  *core.AnimationRun
	iconScaleRun  *core.AnimationRun
	iconFadeRun   *core.AnimationRun
	sheenRun      *core.AnimationRun
	tipProg       float64 // 悬停正文 tip 的入场进度 0→1
	tipRun        *core.AnimationRun
	tipArmed      bool // tipEnter 已排队，避免 OnMouseEnter + OnFocus 双触发把 500ms 延迟重置

	themeOpen bool // 主题色下拉是否展开

	// 列表 / 卡片 两种展示
	cardView      bool              // true = 卡片式（hud.json 的 cardView）
	viewSig       *core.Signal[int] // 列表 ↔ 卡片 的结构切换
	cardHover     int               // 鼠标停着的卡片 index（-1 没有）
	cardHoverProg float64           // 悬停抬起进度 0→1
	cardHoverRun  *core.AnimationRun
	cardProg      float64 // 卡片入场进度 0→1（每张按序号错开）
	cardRun       *core.AnimationRun

	// 面板窗口拖动（标题行 OnPan）：位置只记在内存里，重启回到默认位置
	panelDragged   bool
	panelX, panelY int // 拖动后窗口左上角（含阴影边，窗口坐标）
	panelDragOffX  int
	panelDragOffY  int

	// 浮标右键菜单（独立小窗口）：隐藏 / 常开 / 退出
	menuWin  *core.Window
	menuOpen bool

	closing  bool    // 收起动画进行中
	closeGen int     // 收起动画代际：后起的展开/收起会让旧的 done 回调失效
	originX  float64 // 面板缩放原点（相对卡片宽度的百分比 0..100）
	originY  float64 // 同上，高度

	// 收集 / 添加卡片的字段
	cTitle, cCategory, cTags, cBody string
	cErr                            string // 保存失败时的提示（显示在卡片按钮行左侧）
	insertErr                       string // 插入失败时的提示（显示在面板横幅，短暂展开面板可见）

	// 几何（points）
	iconPosX, iconPosY int // 浮标窗口（含阴影边）在屏幕上的位置
	userResized        bool
	userW, userH       int
	layoutSaveMu       sync.Mutex  // 保护 layoutSaveStop 的并发读写
	layoutSaveStop     func() bool // 取消上一次去抖保存

	// hover / 自动收起
	hoverArmed  bool
	hoverSince  time.Time
	insideArmed bool

	// 浮标拖动（View.OnPan）：按下时指针相对窗口左上角的偏移（抓哪儿就保持哪儿）
	dragOffX, dragOffY int

	// 浮标是否被用户藏起来（托盘「显示/隐藏」）
	helperHidden bool

	// 置顶乐观态
	pinPending map[string]bool
	pinSeq     map[string]uint64
	pinAcked   map[string]uint64

	// 划词工具条（文本来自 UI Automation 只读选区，不碰剪贴板）
	barText string
	barHwnd uintptr
	barSeq  int64

	// 最近一次读到的光标（points）
	lastCursorX, lastCursorY int
	cursorKnown              bool

	// 列表行 hover
	hoverRow int

	// 搜索框 / 提示词列表（键盘 ↑↓ 的滚动跟随）
	searchRef *core.Ref
	listRef   *core.Ref

	// 数据加载
	reloading   bool
	reloadAgain bool
}

var h = &hud{
	pinPending: map[string]bool{},
	pinSeq:     map[string]uint64{},
	pinAcked:   map[string]uint64{},
	hoverRow:   -1,
	cardHover:  -1,
	searchRef:  &core.Ref{},
	listRef:    &core.Ref{},
}

func (a *hud) touch() {
	if a.rev != nil {
		a.rev.Update(func(n int) int { return n + 1 })
	}
}

// setCollecting 切「收集卡 ↔ 主面板」：结构信号变了，视图那边才会重建那棵子树。
func (a *hud) setCollecting(v bool) {
	a.collecting = v
	a.catOpen = false // 卡片开/关都把分类下拉收起
	if a.collectingSig != nil {
		a.collectingSig.Set(v)
	}
}

// scrollToActiveNow 把选中的行滚到可视区中间（↑↓ 换选中 / 过滤后夹回时用）。
// Ref 没挂到 List 上时（面板没展开 / 被收集卡挡着）ScrollToIndexAt 自己会空转，安全。
func (a *hud) scrollToActiveNow() {
	if a.listRef == nil {
		return
	}
	row := a.active
	if a.cardView {
		row = a.active / 2 // 卡片模式一行两张卡
	}
	a.listRef.ScrollToIndexAt(row, 0.5, 0, false)
}

// ---------- 应用入口 ----------

func App(app *core.Scope) {
	h.app = app
	h.rev = core.NewSignal(app, 0)
	h.themeSig = core.NewSignal(app, 0)
	h.collectingSig = core.NewSignal(app, false)
	h.chipsSig = core.NewSignal(app, 0)
	h.viewSig = core.NewSignal(app, 0)
	h.panelScale, h.panelFade = 1, 1
	h.iconScale, h.iconFade = 1, 1
	h.sheenVal = 0
	h.cardProg = 1
	h.cardView = snapshotCfg().CardView
	h.helperHidden = snapshotCfg().Hidden // 上次被藏起来了 → 这次启动仍保持隐藏
	h.reload()

	// 浮标（收起态，44×44 图标 + 阴影边）
	h.iconWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: winIconW, Height: winIconW,
		Transparent: true,
		NoActivate:  true,
	}, IconView)

	// 主面板（展开态）
	h.panelWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: winPanelW, Height: winPanelH,
		Transparent: true,
	}, PanelView)

	// 划词工具条（不抢焦点）
	h.barWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: barWinW, Height: barWinH,
		Transparent: true,
		NoActivate:  true,
	}, BarView)

	// 浮标右键菜单（隐藏 / 常开 / 退出）：独立的小窗口，点开时出现在指针旁
	h.menuWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: menuWinW, Height: menuWinH,
		Transparent: true,
	}, MenuView)

	// 初始位置：光标所在的显示器（有记住的位置就用记住的）
	desktop.CursorPoint(app, func(pt core.Point, ok bool) {
		pcx, pcy := 0, 0
		if ok {
			pcx, pcy = int(pt.X), int(pt.Y)
			h.lastCursorX, h.lastCursorY, h.cursorKnown = pcx, pcy, true
		}
		ix, iy := h.initialIconPos(pcx, pcy)
		h.iconPosX, h.iconPosY = ix, iy
		if cfg := snapshotCfg(); cfg.UserW > 0 && cfg.UserH > 0 {
			w, hh := h.clampPanelSize(cfg.UserW, cfg.UserH)
			h.userResized, h.userW, h.userH = true, w, hh
		}
		h.setIconFrame()
		if !h.helperHidden {
			h.iconWin.Show()
			if snapshotCfg().DefaultExpanded {
				h.expandPanelInactive()
			}
		}
	})

	h.installHotkeys()
	writeHelperStatus() // 让主程序托盘知道浮窗现在显示着（Hidden=false）

	// 每 ~250ms 的 tick：悬停展开 / 离开收起 / 拖拽落位（不装全局鼠标钩子）
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			app.Post(h.tick)
		}
	}()

	go pinWorker()
	go watchSelection()
	go trackForeground()
	go watchConfig()

	xinhelper.WaitQuit(func() { app.Post(quitApp) })
	xinhelper.WaitVisibilityToggle(func() { app.Post(h.toggleHelperVisibility) })
	xinhelper.WaitExpand(func() { app.Post(h.expandPanel) })
}

func quitApp() {
	dbg("quit")
	h.app.Quit() // 走 NSGo 的正常退出：托盘图标、窗口等一并 dispose（os.Exit 会留下幽灵托盘图标）
}

// quitFromPanel 面板底部「退出」：先把「启用浮动栏」关掉（hud.json enabled=false）再退出。
//
// 只退进程、不写 enabled=false 的话，设置里「启用浮动栏」仍是开，托盘「提示词浮窗」的
// 勾选（看的是进程在不在、有没有被藏起来）却变灰、浮标也一并消失——用户看到的就是
// 「明明启用了，不知什么时候被取消」。与「设置 → 浮动栏 → 启用浮动栏」保持一致：
// 退出 = 关闭。
func quitFromPanel() {
	disableEnabledFromPanel(cfgPath)
	quitApp()
}

// disableEnabledFromPanel 把 hud.json 的 enabled 置 false（其余字段原样保留）；
// path 为空时什么都不做。
func disableEnabledFromPanel(path string) {
	if path == "" {
		return
	}
	if _, err := xinhelper.UpdateConfig(path, func(c *xinhelper.Config) { c.Enabled = false }); err != nil {
		dbg("quit from panel: persist enabled=false: %v", err)
	}
}

// ---------- 显示器 / 几何 ----------

// workAreaAt 返回 (x,y) 所在显示器的工作区（不含任务栏）；不在任何屏幕上就取最近的。
func (a *hud) workAreaAt(x, y int) rect {
	var areas []rect
	for _, d := range a.app.Env().Displays() {
		b := d.VisibleFrame
		areas = append(areas, rect{int(b.Origin.X), int(b.Origin.Y), int(b.Size.Width), int(b.Size.Height)})
	}
	if len(areas) == 0 {
		return rect{0, 0, 1920, 1080}
	}
	for _, wa := range areas {
		if wa.has(x, y) {
			return wa
		}
	}
	best, bestD := areas[0], math.MaxInt
	for _, wa := range areas {
		dx := wa.X + wa.W/2 - x
		dy := wa.Y + wa.H/2 - y
		if d := dx*dx + dy*dy; d < bestD {
			bestD, best = d, wa
		}
	}
	return best
}

// placePoint 按配置算浮标卡片（44×44）的左上角（贴边；默认右边缘、垂直居中）。
func (a *hud) placePoint(wa rect, width, height int) (int, int) {
	cfg := snapshotCfg()
	switch cfg.Edge {
	case "left":
		return wa.X, wa.Y + int(float64(wa.H-height)*cfg.Y)
	case "top":
		return wa.X + (wa.W-width)/2, wa.Y
	case "bottom":
		return wa.X + (wa.W-width)/2, wa.Y + wa.H - height
	default: // right
		return wa.X + wa.W - width, wa.Y + int(float64(wa.H-height)*cfg.Y)
	}
}

// iconPosOnScreen 浮标（卡片中心点）是否落在某块显示器的范围里。
func (a *hud) iconPosOnScreen(x, y int) bool {
	cx, cy := x+shadowPad+iconSize/2, y+shadowPad+iconSize/2
	for _, d := range a.app.Env().Displays() {
		b := d.Frame
		if cx >= int(b.Origin.X) && cx < int(b.Origin.X+b.Size.Width) && cy >= int(b.Origin.Y) && cy < int(b.Origin.Y+b.Size.Height) {
			return true
		}
	}
	return false
}

// initialIconPos 浮标窗口（含阴影边）的启动位置：上次拖到的位置，否则按配置的边。
func (a *hud) initialIconPos(cursorX, cursorY int) (int, int) {
	if cfg := snapshotCfg(); cfg.IconX != nil && cfg.IconY != nil {
		if a.iconPosOnScreen(*cfg.IconX, *cfg.IconY) {
			return *cfg.IconX, *cfg.IconY
		}
		dbg("saved icon pos %d,%d is off-screen, falling back", *cfg.IconX, *cfg.IconY)
	}
	x, y := a.placePoint(a.workAreaAt(cursorX, cursorY), iconSize, iconSize)
	return x - shadowPad, y - shadowPad
}

// clampPanelSize 把用户拉过的面板尺寸夹回当前显示器可用范围。
func (a *hud) clampPanelSize(w, hh int) (int, int) {
	minW, minH := 300+2*shadowPad, 260+2*shadowPad
	wa := a.workAreaAt(0, 0)
	if a.panelWin != nil {
		fr := a.panelWin.Frame()
		wa = a.workAreaAt(int(fr.X), int(fr.Y))
	}
	if minW > wa.W {
		minW = wa.W
	}
	if minH > wa.H {
		minH = wa.H
	}
	if w < minW {
		w = minW
	}
	if hh < minH {
		hh = minH
	}
	if w > wa.W {
		w = wa.W
	}
	if hh > wa.H {
		hh = wa.H
	}
	return w, hh
}

// expandPoint 以浮标中心 (cx, cy) 为锚点算展开面板（卡片）的位置：浮标靠哪条边就贴哪条边。
func (a *hud) expandPoint(cx, cy, w, hh int) (int, int) {
	wa := a.workAreaAt(cx, cy)
	dl := cx - wa.X
	dr := wa.X + wa.W - cx
	dt := cy - wa.Y
	db := wa.Y + wa.H - cy
	var x, y int
	switch {
	case dr <= dl && dr <= dt && dr <= db: // 右边
		x = wa.X + wa.W - w
		y = cy - hh/2
	case dl <= dt && dl <= db: // 左边
		x = wa.X
		y = cy - hh/2
	case dt <= db: // 上边
		y = wa.Y
		x = cx - w/2
	default: // 下边
		y = wa.Y + wa.H - hh
		x = cx - w/2
	}
	if x < wa.X {
		x = wa.X
	}
	if x+w > wa.X+wa.W {
		x = wa.X + wa.W - w
	}
	if y < wa.Y {
		y = wa.Y
	}
	if y+hh > wa.Y+wa.H {
		y = wa.Y + wa.H - hh
	}
	return x, y
}

// ---------- 窗口操作 ----------

func (a *hud) setIconFrame() {
	if a.iconWin == nil {
		return
	}
	a.iconWin.SetFrame(core.WindowFrame{
		X: core.Points(a.iconPosX), Y: core.Points(a.iconPosY),
		Width: winIconW, Height: winIconW, Move: true,
	})
}

// resizePanel 由面板边缘拖拽把手调用：夹回可用范围、立即改窗口尺寸并记住用户尺寸。
func (a *hud) resizePanel(w, hh int) {
	if a.panelWin == nil {
		return
	}
	w, hh = a.clampPanelSize(w, hh)
	a.userResized, a.userW, a.userH = true, w, hh
	fr := a.panelWin.Frame()
	wa := a.workAreaAt(int(fr.X+fr.Width/2), int(fr.Y+fr.Height/2))
	x, y := int(fr.X), int(fr.Y)
	if x+w > wa.X+wa.W {
		x = wa.X + wa.W - w
	}
	if x < wa.X {
		x = wa.X
	}
	if y+hh > wa.Y+wa.H {
		y = wa.Y + wa.H - hh
	}
	if y < wa.Y {
		y = wa.Y
	}
	a.panelWin.SetFrame(core.WindowFrame{
		X: core.Points(x), Y: core.Points(y),
		Width: core.Points(w), Height: core.Points(hh), Move: true,
	})
	a.panelX, a.panelY = x, y
}

// ---------- 展开 / 收起动画 ----------

// 缓动：展开带一点回弹（outBack），收起往里收（inCubic）。
var (
	easeOutBack  = core.BezierEasing(core.Curve{X1: 0.34, Y1: 1.56, X2: 0.64, Y2: 1})
	easeOutCubic = core.BezierEasing(core.Curve{X1: 0.22, Y1: 0.61, X2: 0.36, Y2: 1})
	easeInCubic  = core.BezierEasing(core.Curve{X1: 0.32, Y1: 0, X2: 0.67, Y2: 0.78})
)

// animTimeUnit 动画时长单位：正常 1ms；排查动画时可临时调大做慢放。
var animTimeUnit = time.Millisecond

func animDur(ms int) time.Duration { return time.Duration(ms) * animTimeUnit }

// setOrigin 用展开时算出的卡片左上角 (x, y) 与窗口尺寸 (w, hh) 求缩放原点（百分比）：
// 面板从浮标这一侧「长出来」，缩到最小时缩回浮标处。
// 不用 Frame()：刚 SetFrame 完立刻读还是旧值（第一帧会读成 0,0）。
func (a *hud) setOrigin(x, y, w, hh int) {
	icx := float64(a.iconPosX + shadowPad + iconSize/2)
	icy := float64(a.iconPosY + shadowPad + iconSize/2)
	cardW := float64(w - 2*shadowPad)
	cardH := float64(hh - 2*shadowPad)
	ox := (icx - float64(x)) / cardW
	oy := (icy - float64(y)) / cardH
	a.originX = clamp01(ox) * 100
	a.originY = clamp01(oy) * 100
	dbg("origin %.0f,%.0f (x=%d y=%d w=%d h=%d)", a.originX, a.originY, x, y, w, hh)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// animTo 把某数值在 ms 内从 cur 缓动到 to：每帧写回并 touch 重画；开始时停掉同类上一段动画。
func (a *hud) animTo(slot **core.AnimationRun, set func(float64), cur, to float64, ms int, e core.Easing, done func(bool)) {
	if a.app == nil {
		return
	}
	if *slot != nil {
		(*slot).Stop()
	}
	*slot = a.app.Tween(cur, to, core.TimingConfig{Duration: animDur(ms), Easing: e}, func(v float64) {
		set(v)
		a.touch()
	}, done)
}

// playSheen 展开时让一道高光斜着扫过玻璃一次（sheenVal 0→1）。
func (a *hud) playSheen() {
	if a.app == nil {
		return
	}
	if a.sheenRun != nil {
		a.sheenRun.Stop()
	}
	a.sheenVal = 0
	a.touch()
	a.sheenRun = a.app.Tween(0, 1, core.TimingConfig{Duration: animDur(660), Delay: animDur(70), Easing: easeOutCubic}, func(v float64) {
		a.sheenVal = v
		a.touch()
	}, nil)
}

// tipEnter 鼠标停在某条提示词上：延迟（对齐 NSGo tooltip 的 500ms）后播正文 tip 的入场动画。
// tipArmed 防重入：OnMouseEnter 与 OnFocus 接连触发时，只排一次（不然延迟会被重置）。
func (a *hud) tipEnter() {
	if a.app == nil || a.tipArmed {
		return
	}
	a.tipArmed = true
	if a.tipRun != nil {
		a.tipRun.Stop()
	}
	a.tipProg = 0
	a.touch()
	a.tipRun = a.app.Tween(0, 1, core.TimingConfig{Duration: animDur(320), Delay: animDur(500), Easing: easeOutBack}, func(v float64) {
		a.tipProg = v
		a.touch()
	}, nil)
}

// tipLeave 鼠标离开：停掉入场动画并复原（tip 本身由 NSGo 收起）。
func (a *hud) tipLeave() {
	a.tipArmed = false
	if a.tipRun != nil {
		a.tipRun.Stop()
		a.tipRun = nil
	}
	if a.tipProg != 0 {
		a.tipProg = 0
		a.touch()
	}
}

// stopIntroAnims 面板收起时停掉只服务于展开态的两段动画（扫光 / 悬停 tip 入场）并归零，
// 免得窗口藏起来后 Tween 还在空转重画；不清的话下次展开的首次悬停也可能跳过入场动画。
func (a *hud) stopIntroAnims() {
	if a.sheenRun != nil {
		a.sheenRun.Stop()
		a.sheenRun = nil
	}
	if a.tipRun != nil {
		a.tipRun.Stop()
		a.tipRun = nil
	}
	if a.cardHoverRun != nil {
		a.cardHoverRun.Stop()
		a.cardHoverRun = nil
	}
	if a.cardRun != nil {
		a.cardRun.Stop()
		a.cardRun = nil
	}
	a.sheenVal, a.tipProg, a.tipArmed = 0, 0, false
	a.cardHover, a.cardHoverProg, a.cardProg = -1, 0, 1
}

// animatePanelOpen 展开动画：气泡从浮标处弹出来（轻微过冲）淡入；浮标放大融化。
func (a *hud) animatePanelOpen(fresh bool) {
	if fresh {
		// 先把起始帧摆好再 Show，避免闪一帧「完全展开」
		a.panelScale, a.panelFade = 0.22, 0
		a.touch()
		a.panelWin.Show()
	}
	a.animTo(&a.panelScaleRun, func(v float64) { a.panelScale = v }, a.panelScale, 1, 400, easeOutBack, nil)
	a.animTo(&a.panelFadeRun, func(v float64) { a.panelFade = v }, a.panelFade, 1, 240, easeOutCubic, nil)
	a.animTo(&a.iconScaleRun, func(v float64) { a.iconScale = v }, a.iconScale, 1.4, 170, easeOutCubic, nil)
	a.animTo(&a.iconFadeRun, func(v float64) { a.iconFade = v }, a.iconFade, 0, 150, easeOutCubic, func(finished bool) {
		if finished && a.open && !a.helperHidden {
			a.iconWin.Hide()
		}
	})
	a.playSheen()
}

// expandPanel 展开面板：显示、聚焦、重读提示词。
func (a *hud) expandPanel() { a.expandPanelWith(true) }

// expandPanelInactive 悬停展开 / 默认展开：显示但不抢焦点。
func (a *hud) expandPanelInactive() { a.expandPanelWith(false) }

func (a *hud) expandPanelWith(activate bool) {
	if a.panelWin == nil {
		return
	}
	wasOpen := a.open
	a.open = true
	a.closing = false
	a.closeGen++ // 让上一段收起的 done 回调失效
	a.reloadAsync()
	w, hh := winPanelW, winPanelH
	if a.userResized {
		w, hh = a.userW, a.userH
	}
	if !wasOpen {
		// 浮标是「卡片 + 阴影边」的窗口：用卡片中心当锚点
		cx := a.iconPosX + shadowPad + iconSize/2
		cy := a.iconPosY + shadowPad + iconSize/2
		var x, y int
		if a.panelDragged {
			// 这次运行里拖动过：回到上次拖到的位置（重启后不保留，回默认展开点）
			x, y = a.draggedCardPos(w-2*shadowPad, hh-2*shadowPad)
		} else {
			x, y = a.expandPoint(cx, cy, w-2*shadowPad, hh-2*shadowPad)
		}
		a.panelWin.SetFrame(core.WindowFrame{
			X: core.Points(x - shadowPad), Y: core.Points(y - shadowPad),
			Width: core.Points(w), Height: core.Points(hh), Move: true,
		})
		a.setOrigin(x, y, w, hh)
		a.animatePanelOpen(true)
	} else {
		a.iconWin.Hide()
		a.panelWin.Show()
	}
	if activate {
		a.panelWin.Focus()
		if a.searchRef != nil {
			a.searchRef.Focus()
		}
	}
	// 按指针的实际位置初始化「指针进过面板」标记：悬停展开时指针往往还停在浮标上。
	a.insideArmed = a.cursorKnown && a.pointerInPanel(a.lastCursorX, a.lastCursorY)
	a.touch()
	fr := a.panelWin.Frame()
	dbg("expandPanel activate=%v frame=%.0f,%.0f,%.0f,%.0f cursor=%d,%d insideArmed=%v", activate, fr.X, fr.Y, fr.Width, fr.Height, a.lastCursorX, a.lastCursorY, a.insideArmed)
}

// collapsePanel 收起成 44×44 浮标（回到浮标原来的位置）：先播收回动画，缩回浮标处后再换回浮标。
func (a *hud) collapsePanel() {
	a.open = false
	a.setCollecting(false)
	a.addMode = false
	a.themeOpen = false
	a.query = ""
	a.active = 0
	a.keepOpen = false
	a.insideArmed = false
	a.hoverArmed = false // 鼠标还停在图标上的话，先移开才允许再次悬停展开
	a.hoverSince = time.Time{}
	a.stopIntroAnims() // 扫光 / 悬停 tip 入场动画停掉归零
	a.touch()
	if a.panelWin == nil {
		return
	}
	if a.closing {
		return
	}
	a.closing = true
	a.closeGen++
	gen := a.closeGen
	a.animTo(&a.panelFadeRun, func(v float64) { a.panelFade = v }, a.panelFade, 0, 190, easeInCubic, nil)
	a.animTo(&a.panelScaleRun, func(v float64) { a.panelScale = v }, a.panelScale, 0.22, 230, easeInCubic, func(finished bool) {
		if gen != a.closeGen {
			return // 已被更晚的展开 / 收起取代，旧回调不再动状态
		}
		a.closing = false
		if !finished || a.open {
			return
		}
		a.panelWin.Hide()
		if a.iconWin != nil && !a.helperHidden {
			// 先把浮标摆到「弹回」的起始帧再显示，避免闪一帧旧状态
			a.iconScale, a.iconFade = 0.55, 0
			a.touch()
			a.iconWin.Show()
			a.animTo(&a.iconScaleRun, func(v float64) { a.iconScale = v }, a.iconScale, 1, 320, easeOutBack, nil)
			a.animTo(&a.iconFadeRun, func(v float64) { a.iconFade = v }, a.iconFade, 1, 200, easeOutCubic, nil)
		}
		dbg("collapsePanel: done")
	})
	dbg("collapsePanel")
}

func (a *hud) togglePanel() {
	if a.open {
		a.collapsePanel()
	} else {
		a.expandPanel()
	}
}

// snapIconToEdge 松手后把浮标吸到所在显示器的工作区边缘，并夹在工作区内。
func (a *hud) snapIconToEdge() {
	cx, cy := a.iconPosX+shadowPad, a.iconPosY+shadowPad // 卡片左上角
	wa := a.workAreaAt(cx+iconSize/2, cy+iconSize/2)
	// 贴近屏幕（工作区）边缘 8px 以内才吸过去；中间随便放
	const snap = 8
	if cx <= wa.X+snap {
		cx = wa.X
	} else if cx+iconSize >= wa.X+wa.W-snap {
		cx = wa.X + wa.W - iconSize
	}
	if cy <= wa.Y+snap {
		cy = wa.Y
	} else if cy+iconSize >= wa.Y+wa.H-snap {
		cy = wa.Y + wa.H - iconSize
	}
	if cx < wa.X {
		cx = wa.X
	}
	if cx > wa.X+wa.W-iconSize {
		cx = wa.X + wa.W - iconSize
	}
	if cy < wa.Y {
		cy = wa.Y
	}
	if cy > wa.Y+wa.H-iconSize {
		cy = wa.Y + wa.H - iconSize
	}
	a.iconPosX, a.iconPosY = cx-shadowPad, cy-shadowPad
	a.setIconFrame()
	dbg("snap icon -> %d,%d", a.iconPosX, a.iconPosY)
}

// scheduleLayoutSave 去抖后把浮标位置 / 面板尺寸写回 hud.json。
func (a *hud) scheduleLayoutSave(delay time.Duration) {
	a.layoutSaveMu.Lock()
	if a.layoutSaveStop != nil {
		a.layoutSaveStop()
	}
	a.layoutSaveStop = a.app.AfterFunc(delay, func() {
		a.layoutSaveMu.Lock()
		a.layoutSaveStop = nil
		a.layoutSaveMu.Unlock()
		saveLayout()
	})
	a.layoutSaveMu.Unlock()
}

// saveLayout 把浮标位置与面板尺寸写回 hud.json（只改浮窗自己的字段）。
func saveLayout() {
	iconX, iconY := h.iconPosX, h.iconPosY
	userW, userH := 0, 0
	if h.userResized {
		userW, userH = h.userW, h.userH
	}
	next, err := xinhelper.UpdateConfig(cfgPath, func(c *xinhelper.Config) {
		x, y := iconX, iconY
		c.IconX, c.IconY = &x, &y
		if userW > 0 && userH > 0 {
			c.UserW, c.UserH = userW, userH
		}
	})
	if err != nil {
		dbg("saveLayout: %v", err)
		return
	}
	storeCfg(next)
	dbg("layout saved: icon=%d,%d size=%dx%d", iconX, iconY, userW, userH)
}

// toggleHelperVisibility 主程序托盘「提示词浮窗」：显示 / 隐藏浮动图标。
// 变完写一次 hud-status.json，主程序托盘的勾选（每 2 秒轮询）才能跟上。
func (a *hud) toggleHelperVisibility() {
	a.hideMenu() // 浮标一藏 / 一露，右键菜单都跟着收起
	if !a.helperHidden {
		a.helperHidden = true
		a.iconWin.Hide()
		a.panelWin.Hide()
		writeHelperStatus()
		a.persistHidden(true)
		dbg("helper hidden")
		return
	}
	if a.open {
		a.collapsePanel()
	}
	a.helperHidden = false
	a.iconWin.Show()
	a.touch()
	writeHelperStatus()
	a.persistHidden(false)
	dbg("helper shown")
}

// inRect 点 (p) 是否落在窗口矩形内（坐标都是 screen points）。
func inRect(f core.WindowFrame, p core.Point) bool {
	return float64(p.X) >= float64(f.X) && float64(p.X) <= float64(f.X+f.Width) &&
		float64(p.Y) >= float64(f.Y) && float64(p.Y) <= float64(f.Y+f.Height)
}

// applyHiddenFromConfig 外部（主程序）改了 hud.json 的 hidden 时，把浮标显示状态跟过去。
//
// 正常的托盘切换是命名事件 → toggleHelperVisibility 自己改；这条是兜底（直接改配置文件、
// 或主程序清了 hidden 而 helper 还在跑）。
func (a *hud) applyHiddenFromConfig(hidden bool) {
	if a.helperHidden == hidden {
		return
	}
	if hidden {
		a.hideMenu()
	}
	a.helperHidden = hidden
	if hidden {
		a.collapsePanel() // helperHidden=true 时它不会再把浮标显示出来
		a.iconWin.Hide()
	} else if !a.open {
		a.iconWin.Show()
	}
	a.hoverArmed = false
	a.hoverSince = time.Time{}
	writeHelperStatus()
	a.touch()
	dbg("hidden (config) -> %v", hidden)
}

// persistHidden 把「浮标显示 / 隐藏」记进 hud.json：下次启动按这个状态来，而不是默认显示。
func (a *hud) persistHidden(hidden bool) {
	next, err := xinhelper.UpdateConfig(cfgPath, func(c *xinhelper.Config) { c.Hidden = hidden })
	if err != nil {
		dbg("persist hidden: %v", err)
		return
	}
	storeCfg(next)
}

// ---------- tick：悬停展开 / 离开收起 / 拖拽落位 ----------

func (a *hud) tick() {
	a.menuTick() // 右键菜单：点了别处（前台换了窗口）就收起
	desktop.CursorPoint(a.app, func(pt core.Point, ok bool) {
		if !ok {
			return
		}
		a.lastCursorX, a.lastCursorY, a.cursorKnown = int(pt.X), int(pt.Y), true
		a.tickAt(int(pt.X), int(pt.Y))
	})
}

func (a *hud) tickAt(px, py int) {
	if a.open {
		if a.pointerInPanel(px, py) || a.onIconAnchor(px, py) {
			a.insideArmed = true
		} else if a.insideArmed && !a.keepOpen && !a.collecting {
			fr := a.panelWin.Frame()
			dbg("mouse left window -> collapse (px=%d py=%d frame=%.0f,%.0f,%.0f,%.0f)", px, py, fr.X, fr.Y, fr.Width, fr.Height)
			a.collapsePanel()
		}
		return
	}

	if a.helperHidden {
		return
	}
	if a.menuOpen {
		return // 右键菜单开着：不悬停展开
	}
	if !snapshotCfg().HoverExpand {
		a.hoverArmed = true
		a.hoverSince = time.Time{}
		return
	}
	if !a.onIconAnchor(px, py) {
		a.hoverArmed = true
		a.hoverSince = time.Time{}
		return
	}
	if !a.hoverArmed {
		return
	}
	if a.hoverSince.IsZero() {
		a.hoverSince = time.Now()
		return
	}
	if time.Since(a.hoverSince) >= hoverDwell {
		a.hoverSince = time.Time{}
		dbg("hover dwell expand")
		a.expandPanelInactive()
	}
}

// pointerInPanel 指针是不是在展开态面板的卡片范围里（窗口含四周阴影边，给 12px 容差）。
func (a *hud) pointerInPanel(px, py int) bool {
	if a.panelWin == nil {
		return false
	}
	fr := a.panelWin.Frame()
	const pad = 12
	x0 := int(fr.X) + shadowPad - pad
	y0 := int(fr.Y) + shadowPad - pad
	x1 := int(fr.X+fr.Width) - shadowPad + pad
	y1 := int(fr.Y+fr.Height) - shadowPad + pad
	return px >= x0 && px <= x1 && py >= y0 && py <= y1
}

// onIconAnchor 指针是不是在「浮标卡片」的位置上（不是整个含阴影边的窗口）。
func (a *hud) onIconAnchor(px, py int) bool {
	x0, y0 := a.iconPosX+shadowPad, a.iconPosY+shadowPad
	return px >= x0 && px < x0+iconSize && py >= y0 && py < y0+iconSize
}

// iconPan 浮标拖动（View.OnPan）。
//
// 位置一律从 ev.ScreenPosition（绝对屏幕坐标，和 Frame / SetWindowFrame 同一坐标系）算：
// ev.Translation 在 Windows 上是「相对窗口的客户区坐标差」，窗口一移动它就会往回跳，不能用来拖窗口。
// GestureBegan 时记下「指针 − 窗口左上角」的偏移，之后窗口左上角 = 指针 − 偏移，跟手不跳。
// 松手（Ended / Cancelled）时 snapIconToEdge：贴边 <8px 吸边，否则就地放下（并夹在工作区内），然后落盘位置。
func (a *hud) iconPan(ev core.PanEvent) {
	sx := int(math.Round(float64(ev.ScreenPosition.X)))
	sy := int(math.Round(float64(ev.ScreenPosition.Y)))
	switch ev.Phase {
	case core.GestureBegan:
		a.dragOffX, a.dragOffY = sx-a.iconPosX, sy-a.iconPosY
		a.hoverArmed = false // 拖完鼠标还停在图标上：先移开再允许悬停展开
		a.hoverSince = time.Time{}
		dbg("icon drag begin at %d,%d off=%d,%d", a.iconPosX, a.iconPosY, a.dragOffX, a.dragOffY)
	case core.GestureChanged:
		a.iconPosX, a.iconPosY = sx-a.dragOffX, sy-a.dragOffY
		a.setIconFrame()
	case core.GestureEnded, core.GestureCancelled:
		a.iconPosX, a.iconPosY = sx-a.dragOffX, sy-a.dragOffY
		a.snapIconToEdge()
		a.scheduleLayoutSave(300 * time.Millisecond)
		a.hoverArmed = false
		a.hoverSince = time.Time{}
		dbg("icon drag end -> %d,%d", a.iconPosX, a.iconPosY)
	}
}

// ---------- 非侵入式划词检测（零系统钩子、零剪贴板写入） ----------

// watchSelection 低频检测左键「按下 → 松开」并用 UI Automation 只读选区。
// 只用用户态 GetAsyncKeyState，不安装 WH_MOUSE_LL 之类的全局系统钩子，
// 不会拦截或拖慢系统鼠标输入；划词助手关闭时完全不读选区。
func watchSelection() {
	t := time.NewTicker(180 * time.Millisecond)
	defer t.Stop()
	wasDown := false
	for range t.C {
		down := xinhelper.LeftButtonDown()
		if down && !wasDown {
			// 在别处按下 = 选区将改变 → 划词工具条立刻收起；点工具条自己不收。
			desktop.CursorPoint(h.app, func(pt core.Point, ok bool) {
				if ok && h.barWin != nil && h.barWin.Visible() && inRect(h.barWin.Frame(), pt) {
					return
				}
				h.app.Post(func() { h.barClose() })
			})
		}
		if wasDown && !down && snapshotCfg().WordHandle {
			go onDragSelect()
		}
		wasDown = down
	}
}

// onDragSelect 拖选松手后通过 UI Automation 只读选区文本，有字就在鼠标旁显示划词工具条。
// 全程不调用 SendInput、不打开剪贴板、不改剪贴板内容或序列号。
func onDragSelect() {
	if !snapshotCfg().WordHandle {
		return
	}
	fg := xinhelper.ForegroundWindow()
	if fg != 0 {
		if xinhelper.WindowProcessID(fg) == uint32(os.Getpid()) {
			return // 我们自己的窗口
		}
		if xinhelper.IsConsoleWindow(fg) {
			return // 终端不需要划词工具条
		}
	}
	time.Sleep(60 * time.Millisecond)
	text := strings.TrimSpace(xinhelper.SelectedText())
	if text == "" {
		return
	}
	showRocket(text, fg)
}

// showRocket 在鼠标旁显示划词工具条（5 秒没人理就自己收起来）。
func showRocket(text string, fg uintptr) {
	h.app.Post(func() {
		h.barText = text
		h.barHwnd = fg
		h.barSeq++
		seq := h.barSeq
		desktop.CursorPoint(h.app, func(pt core.Point, ok bool) {
			if !ok {
				return
			}
			x, y := int(pt.X)+12, int(pt.Y)+16
			wa := h.workAreaAt(x, y)
			if x+rocketWidth > wa.X+wa.W {
				x = wa.X + wa.W - rocketWidth
			}
			if y+rocketHeight > wa.Y+wa.H {
				y = wa.Y + wa.H - rocketHeight
			}
			if x < wa.X {
				x = wa.X
			}
			if y < wa.Y {
				y = wa.Y
			}
			h.barWin.SetFrame(core.WindowFrame{
				X: core.Points(x - barPad), Y: core.Points(y - barPad),
				Width: barWinW, Height: barWinH, Move: true,
			})
			h.barWin.Show()
			h.touch()
			h.app.AfterFunc(rocketLife, func() {
				if h.barSeq == seq {
					h.barWin.Hide()
				}
			})
		})
	})
}

// collectFromHotkey 全局收集快捷键（默认 Ctrl+Alt+S）：UIA 只读选区 → 弹收纳卡。
// 当前应用不支持 UIA 选区时只读剪贴板文本兜底（用户自己复制的内容，只读不写）。
func collectFromHotkey() {
	go func() {
		text := strings.TrimSpace(xinhelper.SelectedText())
		if text == "" {
			text = strings.TrimSpace(xinhelper.GetClipboardText())
		}
		dbg("collect hotkey: got %d chars", len(text))
		if text == "" {
			return
		}
		h.app.Post(func() { showCollect(text) })
	}()
}

// showCollect 展开窗口并显示「收纳卡」（收集来的文字）。
func showCollect(text string) {
	h.expandPanel()
	h.keepOpen = true // 收纳卡是「从别处选中的文字」进来的，别因为鼠标不在窗口里就收掉
	h.setCollecting(true)
	h.addMode = false
	h.cBody = text
	h.cTitle = clipTitle(text)
	h.cTags = ""
	h.cErr = ""
	h.cCategory = snapshotCfg().ResolveCollectCategory()
	h.touch()
	dbg("showCollect: %d chars", len(text))
}

// ---------- 全局快捷键 ----------

func (a *hud) installHotkeys() {
	if a.hkScope != nil {
		a.hkScope.Dispose()
		a.hkScope = nil
	}
	a.hkScope = a.app.Child()
	cfg := snapshotCfg()
	type reg struct {
		combo string
		hk    *desktop.HotKey
	}
	var regs []reg
	if k := strings.TrimSpace(cfg.ToggleHotkey); k != "" {
		combo := k
		hk := desktop.RegisterHotKey(a.hkScope, strings.ToLower(k), func() {
			a.app.Post(a.togglePanel)
		})
		regs = append(regs, reg{combo, hk})
	}
	if k := strings.TrimSpace(cfg.CollectHotkey); k != "" {
		combo := k
		hk := desktop.RegisterHotKey(a.hkScope, strings.ToLower(k), func() {
			collectFromHotkey()
		})
		regs = append(regs, reg{combo, hk})
	}
	if len(regs) == 0 {
		hotkeyFailures = nil
		writeHelperStatus()
		return
	}
	a.hkScope.Effect(func() {
		var failures []hotkeyFailure
		for _, r := range regs {
			if r.hk.State() == desktop.HotKeyTaken {
				failures = append(failures, hotkeyFailure{Combo: r.combo, Detail: "taken"})
			}
		}
		hotkeyFailures = failures
		for _, f := range failures {
			dbg("hotkey: %s: %s", f.Combo, f.Detail)
		}
		writeHelperStatus()
		if h.rev != nil {
			h.touch()
		}
	})
}

// ---------- 后台循环 ----------

// trackForeground 记住「上一个不是本进程的前台窗口」——插入前要靠它切回去。
func trackForeground() {
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	myPID := uint32(os.Getpid())
	for range t.C {
		fg := xinhelper.ForegroundWindow()
		if fg == 0 {
			continue
		}
		if xinhelper.WindowProcessID(fg) == myPID {
			continue // 本进程自己的窗口（浮标 / 面板 / 划词工具条）不算
		}
		if lastForeground.Swap(fg) != fg {
			dbg("foreground -> %d", fg)
		}
	}
}

// promptsFingerprint 给「提示词库」拍一个指纹：promptRoot 下所有 .md 的 路径+大小+mtime，
// 外加 vault.db（及 -wal）的 大小+mtime —— 卡片置顶表 prompt_pins 在那里。
//
// 主程序新增 / 编辑 / 删除提示词、切换置顶版本，或者别处直接改了 md 文件，指纹都会变；
// watchConfig 每秒比一次，变了就让浮窗重读（面板已展开时列表当场更新，不用等重新展开）。
var promptsFPWarnOnce sync.Once

func promptsFingerprint() string {
	var b strings.Builder
	if err := filepath.WalkDir(promptsRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		if info, e := d.Info(); e == nil {
			fmt.Fprintf(&b, "%s|%d|%d\n", path, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	}); err != nil {
		// 目录读不了（被删 / 路径写错）→ 指纹只剩 vault.db 那两行，md 怎么变都不会触发重读。
		// 只记第一次：这条每秒都会走到。
		promptsFPWarnOnce.Do(func() { dbg("promptsFingerprint: %v", err) })
	}
	if dbPath != "" {
		for _, p := range []string{dbPath, dbPath + "-wal"} {
			if info, err := os.Stat(p); err == nil {
				fmt.Fprintf(&b, "%s|%d|%d\n", p, info.Size(), info.ModTime().UnixNano())
			}
		}
	}
	return b.String()
}

// watchConfig 每 2 秒看下 hud.json / 主程序 config.json / 提示词库有没有被改。
func watchConfig() {
	last, lastMain := modTime(cfgPath), modTime(mainCfgPath)
	lastPrompts := promptsFingerprint()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		// 提示词库变了（主程序新增 / 编辑 / 删除、切置顶版本，或外部改了 md）→ 重读列表
		if sig := promptsFingerprint(); sig != lastPrompts {
			lastPrompts = sig
			dbg("prompts changed → reload")
			h.app.Post(h.reloadAsync)
		}
		if mt := modTime(cfgPath); mt != last {
			last = mt
			next, err := xinhelper.LoadConfig(cfgPath)
			if err != nil {
				continue
			}
			prev := snapshotCfg()
			storeCfg(next)
			dbg("config reloaded: wordHandle=%v", next.WordHandle)
			if next.ToggleHotkey != prev.ToggleHotkey || next.CollectHotkey != prev.CollectHotkey {
				h.app.Post(h.installHotkeys)
			}
			if next.Hidden != prev.Hidden {
				hidden := next.Hidden
				h.app.Post(func() { h.applyHiddenFromConfig(hidden) })
			}
			if next.Theme != prev.Theme {
				h.app.Post(func() {
					if applyTheme(resolveTheme()) {
						h.touch()
					}
				})
			}
			if next.CardView != prev.CardView {
				cardView := next.CardView
				h.app.Post(func() { h.setCardView(cardView) })
			}
			h.app.Post(h.touch)
		}
		if mt := modTime(mainCfgPath); mt != lastMain {
			lastMain = mt
			mainCfg, err := config.Load(mainCfgPath, promptsRoot)
			if err != nil {
				dbg("config.json 读失败，语言/主题这次先不动: %v", err)
				continue
			}
			theme := mainCfg.Theme
			lang := mainCfg.Language
			h.app.Post(func() {
				changedLang := setHelperLanguage(lang)
				mainThemeID = theme
				applyTheme(resolveTheme())
				if changedLang {
					writeHelperStatus()
					h.chipsSig.Update(func(n int) int { return n + 1 })
				}
				h.touch()
			})
		}
	}
}

// modTime 文件修改时间（拿不到返回零值）。
func modTime(path string) time.Time {
	if path == "" {
		return time.Time{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// ---------- 数据：重读 / 过滤 / 置顶 / 插入 ----------

func categoryOf(p xinhelper.Prompt) string {
	if c := strings.TrimSpace(p.Category); c != "" {
		return c
	}
	return "未分类"
}

func matchPrompt(p xinhelper.Prompt, q string) bool {
	if strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.Body), q) {
		return true
	}
	for _, t := range p.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// reload 从磁盘重读提示词 + 置顶表，重算分类与过滤结果（同步；启动时用）。
func (a *hud) reload() {
	list, err := xinhelper.LoadPrompts(promptsRoot, loadPins())
	if err != nil {
		dbg("LoadPrompts: %v", err)
	}
	a.applyPrompts(list)
}

// reloadAsync 后台读盘再回到 UI 线程应用（展开面板时用，别卡住展开那一帧）。
func (a *hud) reloadAsync() {
	if a.reloading {
		a.reloadAgain = true
		return
	}
	a.reloading = true
	acked := make(map[string]uint64, len(a.pinAcked))
	for id, seq := range a.pinAcked {
		acked[id] = seq
	}
	go func() {
		list, err := xinhelper.LoadPrompts(promptsRoot, loadPins())
		a.app.Post(func() {
			a.reloading = false
			if err != nil {
				dbg("LoadPrompts: %v", err)
			}
			a.applyPrompts(list)
			a.settlePins(acked)
			a.touch()
			if a.reloadAgain {
				a.reloadAgain = false
				a.reloadAsync()
			}
		})
	}()
}

// applyPrompts 换上一份新读到的提示词，重算分类与过滤结果。
func (a *hud) applyPrompts(list []xinhelper.Prompt) {
	dbg("applyPrompts: %d prompts", len(list))
	a.prompts = list
	seen := map[string]bool{}
	cats := make([]string, 0, 8)
	for _, p := range list {
		c := categoryOf(p)
		if !seen[c] {
			seen[c] = true
			cats = append(cats, c)
		}
	}
	a.cats = cats
	// 选中的分类没了（分类改名 / 删掉）→ 回到「全部」，不然列表会空着
	if a.catFilter != "" && !seen[a.catFilter] {
		a.catFilter = ""
	}
	a.refilter()
	if a.chipsSig != nil {
		a.chipsSig.Update(func(n int) int { return n + 1 })
	}
}

// refilter 按搜索词和分类筛选出 visible。
func (a *hud) refilter() {
	q := strings.ToLower(strings.TrimSpace(a.query))
	out := make([]xinhelper.Prompt, 0, len(a.prompts))
	for _, p := range a.prompts {
		if a.catFilter != "" && categoryOf(p) != a.catFilter {
			continue
		}
		if q != "" && !matchPrompt(p, q) {
			continue
		}
		out = append(out, p)
	}
	a.visible = out
	filterChanged := a.query != a.filterQuery || a.catFilter != a.filterCat
	clamped := false
	if a.active >= len(out) {
		a.active = 0
		clamped = true
	}
	if a.active < 0 {
		a.active = 0
		clamped = true
	}
	a.filterQuery, a.filterCat = a.query, a.catFilter
	// hover 行号越界了（过滤结果换了、列表变短）才清掉；否则保留 ——
	// 后台 reload（提示词库变了）不该把鼠标正停着的那行高亮弄没
	if filterChanged || a.hoverRow >= len(out) {
		a.hoverRow = -1
	}
	if filterChanged || a.cardHover >= len(out) {
		a.cardHover = -1
		a.stopCardHover()
	}
	if filterChanged || clamped {
		a.scrollToActiveNow()
	}
}

// insertPrompt 插入一条提示词：收起面板 → 送到前台窗口光标处。
func (a *hud) insertPrompt(p xinhelper.Prompt) {
	dbg("insertPrompt: %s", p.ID)
	a.collapsePanel()
	go insertText(p)
}

// insertMu 串行化连续点击插入，避免多次 Ctrl+V 与剪贴板备份还原互相交错。
var insertMu sync.Mutex

func insertText(p xinhelper.Prompt) {
	insertMu.Lock()
	defer insertMu.Unlock()
	target := lastForeground.Load()
	dbg("insert: id=%s target=%d", p.ID, target)
	if target != 0 {
		ok := xinhelper.ActivateWindow(target)
		time.Sleep(80 * time.Millisecond)
		dbg("insert: activate=%v fgNow=%d", ok, xinhelper.ForegroundWindow())
	}
	if err := xinhelper.InsertText(p.Body, true); err != nil {
		dbg("insert: %v", err)
		msg := L("插入失败：剪贴板含无法备份的内容，已取消操作", "Insert cancelled: clipboard contains content that cannot be backed up")
		switch {
		case strings.Contains(err.Error(), "E_INSERT_CLIPBOARD_BUSY"):
			msg = L("插入失败：剪贴板暂时被其它程序占用，请稍后重试", "Insert cancelled: clipboard is busy; please try again")
		case strings.Contains(err.Error(), "E_INSERT_CLIPBOARD_CHANGED"):
			msg = L("插入后剪贴板被其它程序改写，未能还原原内容", "Clipboard changed after insert; original content could not be restored")
		case strings.Contains(err.Error(), "E_INSERT_CLIPBOARD_RESTORE_FAILED"):
			msg = L("插入后未能完整还原剪贴板，请注意核对", "Clipboard could not be fully restored after insert")
		}
		// 不改面板显隐、不抢焦点，仅短时显示提示后自动清除，避免残留或跳动。
		h.app.Post(func() {
			h.insertErr = msg
			h.touch()
		})
		go func() {
			time.Sleep(5 * time.Second)
			h.app.Post(func() {
				if h.insertErr == msg {
					h.insertErr = ""
					h.touch()
				}
			})
		}()
		return
	}
	h.app.Post(func() {
		if h.insertErr != "" {
			h.insertErr = ""
			h.touch()
		}
	})
}

func (a *hud) insertActive() {
	if a.active >= 0 && a.active < len(a.visible) {
		a.insertPrompt(a.visible[a.active])
	}
}

// moveVertical ↑↓：列表里一行一条，动一格；卡片式一行两张卡，动两格。
func (a *hud) moveVertical(d int) {
	if a.cardView {
		a.moveActive(2 * d)
		return
	}
	a.moveActive(d)
}

func (a *hud) moveActive(d int) {
	n := len(a.visible)
	if n == 0 {
		return
	}
	prev := a.active
	a.active += d
	if a.active < 0 {
		a.active = 0
	}
	if a.active >= n {
		a.active = n - 1
	}
	if a.active != prev {
		a.scrollToActiveNow()
	}
	dbg("moveActive %d -> %d/%d", prev, a.active, n)
	a.touch()
}

// ---------- 置顶（乐观态 + 串行写库） ----------

type pinWrite struct {
	id     string
	pinned bool
	seq    uint64
}

var (
	pinMu   sync.Mutex
	pinList []pinWrite
	pinWake = make(chan struct{}, 1)
)

func wakePinWorker() {
	select {
	case pinWake <- struct{}{}:
	default:
	}
}

// pinWorker 单 worker 串行消费 pinList：写库顺序 = 点击顺序。
func pinWorker() {
	for {
		<-pinWake
		for {
			pinMu.Lock()
			if len(pinList) == 0 {
				pinMu.Unlock()
				break
			}
			w := pinList[0]
			pinList = pinList[1:]
			pinMu.Unlock()
			err := setPin(w.id, w.pinned)
			h.app.Post(func() { h.finishPin(w.id, w.seq, err) })
		}
	}
}

// pinnedOf 一条提示词当前该显示的置顶态（pending 里有就用 pending）。
func (a *hud) pinnedOf(p xinhelper.Prompt) bool {
	if v, ok := a.pinPending[p.ID]; ok {
		return v
	}
	return p.Pinned
}

// togglePin 点图钉：立刻翻转乐观态并排队写库。
func (a *hud) togglePin(p xinhelper.Prompt) {
	next := !a.pinnedOf(p)
	a.pinPending[p.ID] = next
	a.pinSeq[p.ID]++
	seq := a.pinSeq[p.ID]
	a.touch()
	dbg("togglePin: %s -> %v (seq=%d)", p.ID, next, seq)
	pinMu.Lock()
	pinList = append(pinList, pinWrite{id: p.ID, pinned: next, seq: seq})
	pinMu.Unlock()
	wakePinWorker()
}

// finishPin 一次置顶写库的收尾（UI 线程）。
//
// 写成功：记下已写到的序号（重读回来时据此清 pending），然后重读列表；
// 写失败：把这个 id 的 pending 撤掉并重画 —— 界面不能停在一个没落库的状态上。
func (a *hud) finishPin(id string, seq uint64, err error) {
	if err != nil {
		if a.pinSeq[id] == seq { // 期间没再点过才撤；点过的话 pending 是更新的目标态
			delete(a.pinPending, id)
		}
		a.touch()
	} else {
		a.pinAcked[id] = seq
	}
	a.reloadAsync() // 失败时也重读一次：把界面拉回库里的真实状态
}

// settlePins 重读回来后销掉已经落库的 pending。
//
// acked 是这次重读**开始之前**就已经写成功的序号快照：那一份 pins 一定包含这些写，
// 所以对应的 pending 可以撤了（此后以 p.Pinned 为准）。比它新的点击还留着。
func (a *hud) settlePins(acked map[string]uint64) {
	for id, done := range acked {
		if _, ok := a.pinPending[id]; !ok {
			continue
		}
		if done >= a.pinSeq[id] {
			delete(a.pinPending, id)
		}
	}
}

// loadPins 读置顶表（vault.db 的 prompt_pins）；读不到就当没置顶。
func loadPins() map[string]string {
	if dbPath == "" {
		return map[string]string{}
	}
	conn, err := db.Open(dbPath)
	if err != nil {
		dbg("open db: %v", err)
		return map[string]string{}
	}
	defer conn.Close()
	return xinhelper.LoadPromptPins(conn)
}

// setPin 写一条置顶。
func setPin(id string, pinned bool) error {
	if dbPath == "" {
		return nil
	}
	conn, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	return xinhelper.SetPromptPin(conn, id, pinned)
}

// ---------- 收集 / 添加卡片的动作 ----------

// startAdd 打开「添加提示词」空卡片。
func (a *hud) startAdd() {
	a.setCollecting(true)
	a.addMode = true
	a.cTitle = ""
	a.cTags = ""
	a.cBody = ""
	a.cErr = ""
	a.cCategory = snapshotCfg().ResolveCollectCategory()
	a.touch()
}

// discardCollect 关掉收纳卡 / 添加卡并丢掉草稿字段。
func (a *hud) discardCollect() {
	a.setCollecting(false)
	a.addMode = false
	a.cTitle, a.cCategory, a.cTags, a.cBody, a.cErr = "", "", "", "", ""
	a.collapsePanel()
}

// categoryOptions 分类下拉的选项：现有分类 + 当前值 / 默认值兜底。
func (a *hud) categoryOptions() []string {
	opts := append([]string{}, a.cats...)
	cur := a.cCategory
	if cur == "" {
		cur = snapshotCfg().ResolveCollectCategory()
	}
	found := false
	for _, o := range opts {
		if o == cur {
			found = true
			break
		}
	}
	if !found && cur != "" {
		opts = append(opts, cur)
	}
	return opts
}

// saveCollect 保存收纳卡 / 添加卡：写 md、回写 lastCollectCategory、刷新列表并收起。
func (a *hud) saveCollect() {
	title := strings.TrimSpace(a.cTitle)
	body := strings.TrimSpace(a.cBody)
	if body == "" {
		a.cErr = L("正文不能为空", "Body cannot be empty")
		a.touch()
		return
	}
	if title == "" {
		title = clipTitle(body)
	}
	cat := strings.TrimSpace(a.cCategory)
	if cat == "" {
		cat = snapshotCfg().ResolveCollectCategory()
	}
	p, err := xinhelper.SavePrompt(promptsRoot, xinhelper.SavePromptInput{
		Title: title, Category: cat, Tags: splitTags(a.cTags), Body: body,
	})
	if err != nil {
		dbg("save collect: %v", err)
		a.cErr = L("保存失败，请重试", "Could not save. Please try again.")
		a.touch()
		return
	}
	a.cErr = ""
	next, err := xinhelper.UpdateConfig(cfgPath, func(c *xinhelper.Config) {
		c.LastCollectCategory = p.Category
	})
	if err != nil {
		dbg("save lastCollectCategory: %v", err)
	} else {
		storeCfg(next)
	}
	a.setCollecting(false)
	a.reloadAsync()
	a.collapsePanel()
	dbg("saved prompt: %s", p.ID)
}

// ---------- 划词工具条动作 ----------

// takeBarText 取划词工具条文本。优先用拖选时 UIA 只读到的内容；
// 兜底再读一次 UIA 选区或用户自己复制的剪贴板文本，全程不写剪贴板、不注入按键。
func (a *hud) takeBarText() string {
	text := a.barText
	a.barText = ""
	a.barHwnd = 0
	if strings.TrimSpace(text) != "" {
		return text
	}
	if s := strings.TrimSpace(xinhelper.SelectedText()); s != "" {
		return s
	}
	return xinhelper.GetClipboardText()
}

func (a *hud) barSave() {
	a.barWin.Hide()
	text := a.takeBarText()
	if strings.TrimSpace(text) != "" {
		showCollect(text)
	}
}

func (a *hud) barCopy() {
	a.barWin.Hide()
	text := a.takeBarText()
	if text != "" {
		if err := xinhelper.SetClipboardText(text); err != nil {
			dbg("copy: %v", err)
		}
	}
}

func (a *hud) barClose() {
	a.barWin.Hide()
	a.barText = ""
	a.barHwnd = 0
}

// clipTitle 提示词文本的短格式（收纳卡标题）——与旧 JS 版一致。
func clipTitle(s string) string {
	t := strings.Join(strings.Fields(s), " ")
	r := []rune(t)
	if len(r) > 20 {
		r = r[:20]
	}
	return strings.TrimSpace(string(r))
}

func splitTags(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
