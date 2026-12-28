//go:build windows

package xinhelper

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 的剪贴板与键盘输入调用。
//
// 划词与收集只读 UI Automation 选区或只读剪贴板文本，绝不注入 Ctrl+C、不写剪贴板。
// 只有用户主动点击「快速插入」时才短暂借用剪贴板做一次 Ctrl+V 整段粘贴，
// 且仅在完整备份成功后才动剪贴板，用完逐格式原样还原。
// 逐字符 KEYEVENTF_UNICODE 会被 CPU 上限节流并可能在 UTF-16 代理对处拆断，
// 导致输入断续、缺字，因此插入统一走整段粘贴。

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	procOpenClipboard           = user32.NewProc("OpenClipboard")
	procCloseClipboard          = user32.NewProc("CloseClipboard")
	procEmptyClipboard          = user32.NewProc("EmptyClipboard")
	procCountClipboardFormats   = user32.NewProc("CountClipboardFormats")
	procEnumClipboardFormats    = user32.NewProc("EnumClipboardFormats")
	procGetClipboardData        = user32.NewProc("GetClipboardData")
	procSetClipboardData        = user32.NewProc("SetClipboardData")
	procClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procSendInput               = user32.NewProc("SendInput")
	procSendMessageTimeoutW     = user32.NewProc("SendMessageTimeoutW")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procGetWindowRect           = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcID   = user32.NewProc("GetWindowThreadProcessId")
	procGetAsyncKeyState        = user32.NewProc("GetAsyncKeyState")
	procGetClassNameW           = user32.NewProc("GetClassNameW")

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
	vkLButton = 0x01
	vkV       = 0x56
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

func uintptrToPointer(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func openClipboard() bool {
	for i := 0; i < 5; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(30 * time.Millisecond)
	}
	return false
}

// GetClipboardText 只读剪贴板里的 CF_UNICODETEXT；不会改动任何内容或序列号。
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

// SetClipboardText 仅在用户明确点击「复制」时调用，写入 CF_UNICODETEXT。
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
	return nil
}

// ---------- 剪贴板：多格式备份 / 还原 ----------

// clipboardBackup 是借用剪贴板之前的快照。
type clipboardBackup struct {
	formats []uint32
	data    map[uint32][]byte
	skipped int
	empty   bool
}

func clipboardSeq() uint32 {
	r, _, _ := procClipboardSequenceNumber.Call()
	return uint32(r)
}

func isGDIFormat(f uint32) bool {
	switch f {
	case 2, 3, 9, 14, 0x0080,
		0x0082, 0x0083, 0x0084, 0x0085, 0x0086, 0x0087, 0x0088, 0x0089,
		0x008A, 0x008B, 0x008C, 0x008D, 0x008E:
		return true
	}
	return f >= 0x0300 && f <= 0x03FF
}

// snapshotClipboard 备份所有可存格式；打不开剪贴板时 skipped=1。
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

// canUseClipboard 硬闸门：必须能完整还原，才允许临时写入剪贴板。
func canUseClipboard(skipped int, empty bool) bool {
	return skipped == 0 || empty
}

// restoreClipboard 逐格式原样写回；有没备份下来的格式则什么都不做。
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

	// 先把所有格式的 HGLOBAL 都备齐，再清空剪贴板：
	// 避免半途分配失败时已经抹掉用户原有内容，却只还原了一半格式。
	type prepared struct {
		format uint32
		handle uintptr
	}
	hs := make([]prepared, 0, len(b.formats))
	freeAll := func() {
		for _, it := range hs {
			procGlobalFree.Call(it.handle)
		}
	}
	for _, f := range b.formats {
		data := b.data[f]
		h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
		if h == 0 {
			Debugf("clipboard restore: GlobalAlloc failed for format 0x%X", f)
			freeAll()
			return
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			Debugf("clipboard restore: GlobalLock failed for format 0x%X", f)
			procGlobalFree.Call(h)
			freeAll()
			return
		}
		copy(unsafe.Slice((*byte)(uintptrToPointer(p)), len(data)), data)
		procGlobalUnlock.Call(h)
		hs = append(hs, prepared{format: f, handle: h})
	}
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		Debugf("clipboard restore: EmptyClipboard failed")
		freeAll()
		return
	}
	for _, it := range hs {
		if r, _, _ := procSetClipboardData.Call(uintptr(it.format), it.handle); r == 0 {
			Debugf("clipboard restore: SetClipboardData failed for format 0x%X", it.format)
			procGlobalFree.Call(it.handle)
		}
	}
}

func restoreIfUnchanged(b *clipboardBackup, seq uint32) {
	if clipboardSeq() != seq {
		return // 期间用户或别的程序改写了剪贴板：保留新内容，绝不覆盖
	}
	restoreClipboard(b)
}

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

// waitPasteSettled 等一次粘贴真正落定再还原剪贴板。
func waitPasteSettled(target uintptr, ours uint32, settle, budget time.Duration) {
	wait := settle
	if budget > 0 && budget < wait {
		wait = budget
	}
	syncWindowQueue(target)
	deadline := time.Now().Add(wait)
	for {
		if clipboardSeq() != ours {
			return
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

// InsertText 整段粘贴到当前前台输入框，用完逐格式原样还原剪贴板。
//
// 仅在完整备份成功后才写入，否则返回错误、不触碰剪贴板、不注入按键。
// restoreClipboard 参数仅为兼容调用签名保留，始终强制备份与还原。
func InsertText(text string, _ bool) error {
	if text == "" {
		return nil
	}
	backup := snapshotClipboard()
	if !canUseClipboard(backup.skipped, backup.empty) {
		return errors.New("E_INSERT_CLIPBOARD_UNSAFE: 剪贴板含无法备份的内容，已取消插入")
	}
	if err := SetClipboardText(text); err != nil {
		return err
	}
	ours := clipboardSeq() // 我们刚写进去的那一份
	time.Sleep(30 * time.Millisecond)
	target := ForegroundWindow()
	SendCtrlKey(vkV)
	// 慢速编辑器、远程桌面会在 80ms 之后才取剪贴板：按文本长度给足落定时间，
	// 且最长等 1.2s，避免还原早于目标读取导致粘出旧内容或丢字。
	settle := 120*time.Millisecond + time.Duration(min(len(text)/100, 8))*4*time.Millisecond
	waitPasteSettled(target, ours, settle, 1200*time.Millisecond)
	restoreIfUnchanged(backup, ours)
	return nil
}

// LeftButtonDown 读取鼠标左键当前是否按下（纯用户态 GetAsyncKeyState，无系统钩子）。
func LeftButtonDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(vkLButton)
	return uint16(r)&0x8000 != 0
}

// ForegroundWindow 返回当前前台窗口句柄（0 = 没有）。
func ForegroundWindow() uintptr {
	return uintptr(windows.GetForegroundWindow())
}

// ActivateWindow 把指定窗口切到前台（成功返回 true）。
func ActivateWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procSetForegroundWindow.Call(hwnd)
	return r != 0
}

// WindowProcessID 返回窗口所属进程的 ID（拿不到返回 0）。
func WindowProcessID(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// IsConsoleWindow 该窗口是不是控制台（conhost / Windows Terminal）。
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

// WindowRect 取窗口在屏幕上的物理像素矩形（GetWindowRect）。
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

// SuppressWindowBorder 去掉 Windows 11 给窗口画的那圈细边框。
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
