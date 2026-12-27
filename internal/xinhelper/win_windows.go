//go:build windows

package xinhelper

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 的剪贴板 / 键盘输入调用。
//
// x/sys/windows 里没有 SendInput 与剪贴板函数，这里用 LazySystemDLL 自己包一层。

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procSetClipboardData = user32.NewProc("SetClipboardData")

	procCountClipboardFormats   = user32.NewProc("CountClipboardFormats")
	procEnumClipboardFormats    = user32.NewProc("EnumClipboardFormats")
	procClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")

	procSendInput = user32.NewProc("SendInput")

	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcID = user32.NewProc("GetWindowThreadProcessId")
	procGetAsyncKeyState      = user32.NewProc("GetAsyncKeyState")
	procGetClassNameW         = user32.NewProc("GetClassNameW")
	procSendMessageTimeoutW   = user32.NewProc("SendMessageTimeoutW")

	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	inputKeyboard  = 1
	keyEventfKeyUp = 0x0002

	vkControl = 0x11
	vkShift   = 0x10
	vkMenu    = 0x12
	vkV       = 0x56
	vkC       = 0x43
)

// keybdInput 对应 Win32 的 KEYBDINPUT。
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// input 对应 Win32 的 INPUT（x64 下 40 字节：type + 4 字节对齐 + union 32 字节）。
type input struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte
}

// uintptrToPointer 把 syscall 返回的 uintptr 转成指针。
// 直接写 unsafe.Pointer(p) 会被 go vet 报 "possible misuse of unsafe.Pointer"，
// syscall 场景下用这种转法绕开那条误报。
func uintptrToPointer(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// openClipboard 打开剪贴板；被别的程序占用时重试几次。
func openClipboard() bool {
	for i := 0; i < 5; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(30 * time.Millisecond)
	}
	return false
}

// GetClipboardText 读剪贴板里的文本；没有文本或打不开时返回 ""。
func GetClipboardText() string {
	if !openClipboard() {
		return ""
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(h)
	return windows.UTF16PtrToString((*uint16)(uintptrToPointer(p)))
}

// ---------- 剪贴板：多格式备份 / 还原 ----------
//
// 我们只是临时借用剪贴板（注入 Ctrl+C 读选区、注入 Ctrl+V 插提示词），用完必须原样还回去。
// 但剪贴板是独占的：SetClipboardData 之前必须 EmptyClipboard，所以「还回去」只能自己先
// 把原来的所有格式都存一份字节（HGLOBAL 类格式都能这么存：文本、CF_DIB 位图、CF_HDROP
// 文件列表、HTML/RTF 等注册格式）。备份不了的（GDI 句柄类）宁可不动剪贴板，也不清空。

// clipboardBackup 是剪贴板在「我们动它之前」的快照。
type clipboardBackup struct {
	formats []uint32          // 存下来的格式（还原时按这个顺序写回）
	data    map[uint32][]byte // 每个格式的字节内容
	skipped int               // 没能存的格式个数（GDI 句柄类 / 遍历失败）
	empty   bool              // 动它之前剪贴板本来就是空的
}

// clipboardSeq 剪贴板序列号：任何进程改一次剪贴板内容它就 +1（纯读取不会 +1）。
func clipboardSeq() uint32 {
	r, _, _ := procClipboardSequenceNumber.Call()
	return uint32(r)
}

// isGDIFormat 这个剪贴板格式是不是 GDI 句柄（拿不到 GlobalLock 的普通内存块）。
func isGDIFormat(f uint32) bool {
	switch f {
	case 2, // CF_BITMAP
		3,      // CF_METAFILEPICT
		9,      // CF_PALETTE
		14,     // CF_ENHMETAFILE
		0x0080, // CF_OWNERDISPLAY
		0x0082, 0x0083, 0x0084, 0x0085, 0x0086, 0x0087, 0x0088, 0x0089, 0x008A, 0x008B, 0x008C, 0x008D, 0x008E:
		return true
	}
	return f >= 0x0300 && f <= 0x03FF // CF_GDIOBJFIRST .. CF_GDIOBJLAST
}

// snapshotClipboard 备份剪贴板里所有能存的格式。
//
// 拿不到剪贴板（别的程序正占着）时把 skipped 记成 1：调用方据此跳过还原 —— 宁可不还原，
// 也不能反过来把它清空。
func snapshotClipboard() *clipboardBackup {
	b := &clipboardBackup{data: map[uint32][]byte{}}
	if !openClipboard() {
		b.skipped = 1
		return b
	}
	defer procCloseClipboard.Call()
	if n, _, _ := procCountClipboardFormats.Call(); n == 0 {
		b.empty = true
		return b
	}
	for f := uintptr(0); ; {
		f, _, _ = procEnumClipboardFormats.Call(f)
		if f == 0 {
			break
		}
		format := uint32(f)
		if isGDIFormat(format) {
			b.skipped++
			continue
		}
		h, _, _ := procGetClipboardData.Call(f)
		if h == 0 {
			b.skipped++
			continue
		}
		size, _, _ := procGlobalSize.Call(h)
		if size == 0 {
			b.skipped++
			continue
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			b.skipped++
			continue
		}
		b.data[format] = append([]byte(nil), unsafe.Slice((*byte)(uintptrToPointer(p)), int(size))...)
		procGlobalUnlock.Call(h)
		b.formats = append(b.formats, format)
	}
	return b
}

// restoreClipboard 把剪贴板还原成备份时的样子。
//
//   - 存到了格式且**一个都没漏** → 清空后逐个写回（文本 / 位图 / 文件列表都在里面）；
//   - 动它之前本来就是空的 → 清空；
//   - 有格式没能存下来（GDI 句柄类 / 遍历失败 / 拿不到剪贴板）→ 什么都不做。
//
// 最后一条是「宁可不动剪贴板，也不清空」的兑现：只还原了一部分格式的话，用户原来
// 剪贴板里那些没存下来的东西就被我们抹掉了（文本可能还在、位图没了），比不还原更糟。
func restoreClipboard(b *clipboardBackup) {
	if b == nil {
		return
	}
	if b.skipped > 0 && !b.empty {
		Debugf("clipboard restore skipped: %d of %d formats could not be backed up", b.skipped, len(b.formats)+b.skipped)
		return
	}
	if len(b.formats) == 0 {
		if !b.empty {
			return
		}
		if openClipboard() {
			procEmptyClipboard.Call()
			procCloseClipboard.Call()
		}
		return
	}
	if !openClipboard() {
		return
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	for _, f := range b.formats {
		data := b.data[f]
		h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
		if h == 0 {
			continue
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			procGlobalFree.Call(h)
			continue
		}
		copy(unsafe.Slice((*byte)(uintptrToPointer(p)), len(data)), data)
		procGlobalUnlock.Call(h)
		if r, _, _ := procSetClipboardData.Call(uintptr(f), h); r == 0 {
			procGlobalFree.Call(h) // SetClipboardData 失败时内存还归我们
		}
	}
}

// restoreIfUnchanged 只在剪贴板还是那一份（序列号没变）时才还原：
// 期间用户或别的程序写过剪贴板，就以新的为准，不覆盖别人的内容。
func restoreIfUnchanged(b *clipboardBackup, seq uint32) {
	if clipboardSeq() != seq {
		return
	}
	restoreClipboard(b)
}

// syncWindowQueue 等目标窗口把它队列里的消息消化完。
//
// 给窗口发 WM_NULL 并等它回应：目标处理完我们刚投进去的 Ctrl+V 才会轮到这条 WM_NULL，
// 所以返回时粘贴基本已经发生（SendMessageTimeout 有超时上限，目标挂死也不会卡住我们）。
func syncWindowQueue(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	const (
		wmNull        = 0x0000
		smtoBlock     = 0x0001
		smtoAbortHung = 0x0002
		timeoutMs     = 600
	)
	var result uintptr
	procSendMessageTimeoutW.Call(hwnd, wmNull, 0, 0, smtoBlock|smtoAbortHung, timeoutMs, uintptr(unsafe.Pointer(&result)))
}

// waitPasteSettled 等一次粘贴真正落定再还原剪贴板（原来是硬睡 150ms：Office / Electron /
// 远程桌面还没来取，就已经被还原，粘出来的是上一条剪贴板内容）。
//
// 先和目标窗口同步一次消息队列（我们投进去的 Ctrl+V 在它前面，所以它回应 WM_NULL
// 时粘贴已经开始），再留一小段余量给异步粘贴（Office / 远程桌面会晚一拍去取）。
//
// 注意不能「轮询剪贴板序列号直到它变了」：普通 Ctrl+V **不会**改序列号（只有
// SetClipboardData / EmptyClipboard 才会），那个条件在正常路径上永远不成立，只会
// 白烧完整个预算（每次插入多等 0.5s）。这里只在发现剪贴板真的换了主人时提前返回。
func waitPasteSettled(target uintptr, ours uint32, budget time.Duration) {
	const settle = 80 * time.Millisecond
	wait := settle
	if budget > 0 && budget < wait {
		wait = budget
	}
	syncWindowQueue(target)
	deadline := time.Now().Add(wait)
	for {
		if clipboardSeq() != ours {
			return // 第三方已经改写了剪贴板：粘贴不可能再读我们写的那份，早点还原
		}
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		step := 20 * time.Millisecond
		if left < step {
			step = left
		}
		time.Sleep(step)
	}
}

// SetClipboardText 把文本写进剪贴板（CF_UNICODETEXT）。
func SetClipboardText(text string) error {
	utf16, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	if !openClipboard() {
		return errors.New("xinhelper: 打开剪贴板失败")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(utf16)*2))
	if h == 0 {
		return errors.New("xinhelper: 分配剪贴板内存失败")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return errors.New("xinhelper: 锁定剪贴板内存失败")
	}
	copy(unsafe.Slice((*uint16)(uintptrToPointer(p)), len(utf16)), utf16)
	procGlobalUnlock.Call(h)

	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h)
		return errors.New("xinhelper: 写入剪贴板失败")
	}
	// SetClipboardData 成功后内存归系统所有，不能再 GlobalFree。
	return nil
}

// SendCtrlKey 模拟按下 Ctrl + <vk>（按下与松开都发）。
func SendCtrlKey(vk uint16) {
	inputs := [4]input{
		{typ: inputKeyboard, ki: keybdInput{wVk: vkControl}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vk}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vk, dwFlags: keyEventfKeyUp}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vkControl, dwFlags: keyEventfKeyUp}},
	}
	r, _, sendErr := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(input{}))
	Debugf("SendCtrlKey vk=0x%X sent=%d/4 err=%v", vk, r, sendErr)
}

// keyDown 该键现在是否按着（GetAsyncKeyState 的高位）。
func keyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// WaitKeysReleased 等 Ctrl / Alt / Shift 都松开（最多等 timeout）。
//
// 全局快捷键是在「按键按下」那一刻回调的：这时 Ctrl、Alt 还按着，马上 SendInput 的
// Ctrl+C 会变成 Ctrl+Alt+C，复制不出来。所以先等修饰键松开。
func WaitKeysReleased(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !keyDown(vkControl) && !keyDown(vkMenu) && !keyDown(vkShift) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// InsertText 把文本插到当前光标处：备份剪贴板 → 写文本 → 模拟 Ctrl+V → 等粘贴完成后还原。
//
// 还原走多格式备份（见 snapshotClipboard / restoreClipboard），所以图片、文件列表这些
// 非文本剪贴板不会再被清空；时机也改成「等目标真的取走」而不是硬睡 150ms。
func InsertText(text string, restoreClipboard bool) error {
	var backup *clipboardBackup
	if restoreClipboard {
		backup = snapshotClipboard()
	}
	if err := SetClipboardText(text); err != nil {
		return err
	}
	ours := clipboardSeq() // 我们刚写进去的那一份
	time.Sleep(30 * time.Millisecond)
	target := ForegroundWindow()
	SendCtrlKey(vkV)
	if restoreClipboard {
		waitPasteSettled(target, ours, 500*time.Millisecond)
		restoreIfUnchanged(backup, ours)
	}
	return nil
}

// ForegroundWindow 返回当前前台窗口句柄（0 = 没有）。
func ForegroundWindow() uintptr {
	return uintptr(windows.GetForegroundWindow())
}

// ActivateWindow 把指定窗口切到前台（成功返回 true）。
//
// 用于「从浮窗切回刚才那个应用的输入框」再模拟 Ctrl+V。
func ActivateWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procSetForegroundWindow.Call(hwnd)
	return r != 0
}

// WindowProcessID 返回窗口所属进程的 ID（拿不到返回 0）。
//
// 前台跟踪靠它跳过本进程自己的窗口（主窗 + 划词工具条），不然会把「上一个
// 前台窗口」记成自己，插入就失效了。
func WindowProcessID(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// canUseClipboard 判断这次「借用剪贴板」是否安全。
// 必须允许还原，且原有格式全部备份成功（或本来就是空的）；只要有一种格式备份不了，
// 就绝不能注入 Ctrl+C —— 否则用户原有的图片 / 文件 / 延迟渲染内容会被永久覆盖。
func canUseClipboard(restore bool, skipped int, empty bool) bool {
	if !restore {
		return false
	}
	return skipped == 0 || empty
}

// ReadSelection 模拟 Ctrl+C 读当前选中的文字；读不到或无法安全还原返回 ""。
//
// 不再先清空剪贴板（清空这一步本身就会把用户的图片 / 文件列表弄丢）：先完整备份，
// 再记下剪贴板序列号，等目标把选区写进来（序列号变了）再读。读不到东西就什么都不用还原 ——
// 剪贴板从头到尾没被我们动过。
func ReadSelection(timeout time.Duration, restoreClipboard bool) string {
	if !canUseClipboard(restoreClipboard, 0, true) {
		Debugf("clipboard read skipped: restore disabled")
		return ""
	}
	backup := snapshotClipboard()
	if !canUseClipboard(restoreClipboard, backup.skipped, backup.empty) {
		Debugf("clipboard read skipped: restore=%v skipped=%d empty=%v", restoreClipboard, backup.skipped, backup.empty)
		return ""
	}
	before := clipboardSeq()
	SendCtrlKey(vkC)

	got := ""
	var observed uint32
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		seq := clipboardSeq()
		if seq == before {
			continue // 目标还没把选区写进剪贴板
		}
		observed = seq
		if s := GetClipboardText(); s != "" {
			got = s
			break
		}
	}
	if observed != 0 {
		restoreIfUnchanged(backup, observed)
	}
	return got
}

// IsConsoleWindow 该窗口是不是控制台（conhost / Windows Terminal）。
//
// 终端里拖选文字松手 = 我们注入 Ctrl+C = SIGINT，会把正在跑的命令打断，
// 所以划词助手遇到控制台窗口直接不干活。
func IsConsoleWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	switch windows.UTF16ToString(buf[:n]) {
	case "ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS":
		return true
	}
	return false
}

// WindowRect 取窗口在屏幕上的**物理像素**矩形（GetWindowRect）。
//
// mygo 的窗口坐标是 DIP，钩子给的是物理像素：要拿两者比，就得有一份物理像素的窗口
// 矩形。进程是 per-monitor-DPI-aware（mygo 启动时设的），所以 GetWindowRect 给的就是
// 真实物理像素。hwnd 为 0 或调用失败时 ok=false。
func WindowRect(hwnd uintptr) (x, y, w, h int, ok bool) {
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	var r struct{ Left, Top, Right, Bottom int32 }
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ret == 0 {
		return 0, 0, 0, 0, false
	}
	w, h = int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w <= 0 || h <= 0 {
		return 0, 0, 0, 0, false
	}
	return int(r.Left), int(r.Top), w, h, true
}

// SuppressWindowBorder 去掉 Windows 11 给窗口画的那圈细边框
// （透明浮窗四周不该有一圈窗口线；老系统没有这个属性，调用失败无妨）。
func SuppressWindowBorder(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	const (
		dwmwaBorderColor = 34
		dwmwaColorNone   = 0xFFFFFFFE
	)
	v := uint32(dwmwaColorNone)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&v)), 4)
}
