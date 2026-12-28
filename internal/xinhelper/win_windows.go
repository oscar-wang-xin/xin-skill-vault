//go:build windows

package xinhelper

import (
	"errors"
	"fmt"
	"strings"
	"sync"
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
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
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

	procCopyImage         = user32.NewProc("CopyImage")
	procCopyEnhMetaFileW  = gdi32.NewProc("CopyEnhMetaFileW")
	procCopyMetaFileW     = gdi32.NewProc("CopyMetaFileW")
	procCopyPalette       = gdi32.NewProc("CopyPalette")
	procDeleteObject      = gdi32.NewProc("DeleteObject")
	procDeleteEnhMetaFile = gdi32.NewProc("DeleteEnhMetaFile")
	procDeleteMetaFile    = gdi32.NewProc("DeleteMetaFile")
)

const (
	cfUnicodeText    = 13
	cfMetafilePict   = 3
	cfBitmap         = 2
	cfPalette        = 9
	cfEnhMetafile    = 14
	gmemMoveable     = 0x0002
	imageBitmap      = 0
	maxBackupBytes   = 32 << 20
	maxBackupFormats = 64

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

// clipboardMu 串行化本进程内的剪贴板写入（插入与「复制」按钮）。
var clipboardMu sync.Mutex

func openClipboard() bool {
	for i := 0; i < 8; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(40 * time.Millisecond)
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
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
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

// formatHandle 是 GDI 句柄类格式的独立副本，所有权归我们直到交给系统。
type formatHandle struct {
	format uint32
	handle uintptr
}

// clipboardBackup 是借用剪贴板之前的快照。
type clipboardBackup struct {
	formats []uint32
	data    map[uint32][]byte
	handles []formatHandle
	skipped int
	empty   bool
}

func clipboardSeq() uint32 {
	r, _, _ := procClipboardSequenceNumber.Call()
	return uint32(r)
}

func isGDIFormat(f uint32) bool {
	switch f {
	case cfBitmap, cfMetafilePict, cfPalette, cfEnhMetafile, 0x0080,
		0x0082, 0x0083, 0x0084, 0x0085, 0x0086, 0x0087, 0x0088, 0x0089,
		0x008A, 0x008B, 0x008C, 0x008D, 0x008E:
		return true
	}
	return f >= 0x0300 && f <= 0x03FF
}

// metafilePict 对应 Win32 METAFILEPICT（x64 下 16 字节，hMF 在偏移 12）。
type metafilePict struct {
	mm   int32
	xExt int32
	yExt int32
	_    int32
	hMF  uintptr
}

// copyGDIHandle 为可复制的 GDI 剪贴板格式生成独立副本；
// CF_OWNERDISPLAY / CF_GDIOBJ 等由源窗口持有，无法复制，返回 ok=false。
func copyGDIHandle(f uint32, h uintptr) (uintptr, bool) {
	switch f {
	case cfBitmap:
		r, _, _ := procCopyImage.Call(h, imageBitmap, 0, 0, 0)
		return r, r != 0
	case cfEnhMetafile:
		r, _, _ := procCopyEnhMetaFileW.Call(h, 0)
		return r, r != 0
	case cfPalette:
		r, _, _ := procCopyPalette.Call(h)
		return r, r != 0
	case cfMetafilePict:
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			return 0, false
		}
		src := *(*metafilePict)(uintptrToPointer(p))
		procGlobalUnlock.Call(h)
		cp, _, _ := procCopyMetaFileW.Call(src.hMF, 0)
		if cp == 0 {
			return 0, false
		}
		nh, _, _ := procGlobalAlloc.Call(gmemMoveable, unsafe.Sizeof(metafilePict{}))
		if nh == 0 {
			procDeleteMetaFile.Call(cp)
			return 0, false
		}
		np, _, _ := procGlobalLock.Call(nh)
		if np == 0 {
			procGlobalFree.Call(nh)
			procDeleteMetaFile.Call(cp)
			return 0, false
		}
		src.hMF = cp
		*(*metafilePict)(uintptrToPointer(np)) = src
		procGlobalUnlock.Call(nh)
		return nh, true
	}
	return 0, false
}

func freeGDIHandle(f uint32, h uintptr) {
	if h == 0 {
		return
	}
	switch f {
	case cfBitmap, cfPalette:
		procDeleteObject.Call(h)
	case cfEnhMetafile:
		procDeleteEnhMetaFile.Call(h)
	case cfMetafilePict:
		if p, _, _ := procGlobalLock.Call(h); p != 0 {
			procDeleteMetaFile.Call((*metafilePict)(uintptrToPointer(p)).hMF)
			procGlobalUnlock.Call(h)
		}
		procGlobalFree.Call(h)
	}
}

func freeBackupHandles(b *clipboardBackup) {
	if b == nil {
		return
	}
	for _, it := range b.handles {
		freeGDIHandle(it.format, it.handle)
	}
	b.handles = nil
}

// borrowClipboard 在一次 OpenClipboard 会话内完成「完整备份所有格式 + 写入待粘贴文本」。
//
// GDI 句柄类格式（位图 / 元文件 / 调色板）复制成独立句柄一并备份；只有无法复制的格式
// （如 CF_OWNERDISPLAY）或超出备份上限时才在 EmptyClipboard 之前取消插入，绝不丢用户内容。
func borrowClipboard(text string) (*clipboardBackup, uint32, error) {
	b := &clipboardBackup{data: map[uint32][]byte{}}
	if !openClipboard() {
		return nil, 0, errors.New("E_INSERT_CLIPBOARD_BUSY: 剪贴板暂时被占用，已取消插入")
	}
	closed := false
	closeClip := func() {
		if !closed {
			closed = true
			procCloseClipboard.Call()
		}
	}
	defer closeClip()
	unsafeErr := errors.New("E_INSERT_CLIPBOARD_UNSAFE: 剪贴板含无法备份的内容，已取消插入")

	if n, _, _ := procCountClipboardFormats.Call(); n == 0 {
		b.empty = true
	} else {
		var totalBytes uint64
		for f := uintptr(0); ; {
			f, _, _ = procEnumClipboardFormats.Call(f)
			if f == 0 {
				break
			}
			format := uint32(f)
			if len(b.formats)+len(b.handles) >= maxBackupFormats {
				freeBackupHandles(b)
				return nil, 0, unsafeErr
			}
			h, _, _ := procGetClipboardData.Call(f)
			if h == 0 {
				b.skipped++
				continue
			}
			if isGDIFormat(format) {
				cp, ok := copyGDIHandle(format, h)
				if !ok {
					b.skipped++
					continue
				}
				b.handles = append(b.handles, formatHandle{format: format, handle: cp})
				continue
			}
			size, _, _ := procGlobalSize.Call(h)
			sz := uint64(size)
			if sz == 0 || sz > maxBackupBytes || totalBytes+sz > maxBackupBytes {
				freeBackupHandles(b)
				return nil, 0, unsafeErr
			}
			p, _, _ := procGlobalLock.Call(h)
			if p == 0 {
				b.skipped++
				continue
			}
			b.data[format] = append([]byte(nil), unsafe.Slice((*byte)(uintptrToPointer(p)), int(sz))...)
			procGlobalUnlock.Call(h)
			b.formats = append(b.formats, format)
			totalBytes += sz
		}
		// 还没清空原剪贴板：只要有一个格式没备份下来，就整单取消，绝不半途覆盖。
		if b.skipped > 0 || (len(b.formats)+len(b.handles) == 0) {
			freeBackupHandles(b)
			return nil, 0, unsafeErr
		}
	}

	utf16, err := windows.UTF16FromString(text)
	if err != nil {
		freeBackupHandles(b)
		return nil, 0, err
	}
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(utf16)*2))
	if h == 0 {
		freeBackupHandles(b)
		return nil, 0, errors.New("xinhelper: 分配剪贴板内存失败")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		freeBackupHandles(b)
		return nil, 0, errors.New("xinhelper: 锁定剪贴板内存失败")
	}
	copy(unsafe.Slice((*uint16)(uintptrToPointer(p)), len(utf16)), utf16)
	procGlobalUnlock.Call(h)

	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		procGlobalFree.Call(h)
		freeBackupHandles(b)
		return nil, 0, errors.New("xinhelper: 清空剪贴板失败")
	}
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h)
		freeBackupHandles(b)
		return nil, 0, errors.New("xinhelper: 写入剪贴板失败")
	}
	// 序列号在 CloseClipboard 之后才反映本次写入，必须在释放锁之后读取。
	closeClip()
	return b, clipboardSeq(), nil
}

// restoreClipboard 逐格式原样写回字节与 GDI 副本；失败时返回错误，避免静默丢内容。
func restoreClipboard(b *clipboardBackup) error {
	if b == nil {
		return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 剪贴板快照为空，未能还原")
	}
	if len(b.formats) == 0 && len(b.handles) == 0 {
		if !b.empty {
			return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 剪贴板快照为空，未能还原")
		}
		if !openClipboard() {
			return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 剪贴板暂时被占用，未能还原")
		}
		defer procCloseClipboard.Call()
		if r, _, _ := procEmptyClipboard.Call(); r == 0 {
			return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 清空剪贴板失败，未能还原")
		}
		return nil
	}
	if !openClipboard() {
		freeBackupHandles(b)
		return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 剪贴板暂时被占用，未能还原")
	}
	defer procCloseClipboard.Call()

	// 先把所有字节格式的 HGLOBAL 备齐（GDI 副本已独立），再清空剪贴板。
	type prepared struct {
		format uint32
		handle uintptr
		bytes  bool
	}
	hs := make([]prepared, 0, len(b.formats)+len(b.handles))
	freeAll := func() {
		for _, it := range hs {
			if it.bytes {
				procGlobalFree.Call(it.handle)
			} else {
				freeGDIHandle(it.format, it.handle)
			}
		}
	}
	for _, f := range b.formats {
		data := b.data[f]
		h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
		if h == 0 {
			Debugf("clipboard restore: GlobalAlloc failed for format 0x%X", f)
			freeAll()
			return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 分配还原内存失败")
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			Debugf("clipboard restore: GlobalLock failed for format 0x%X", f)
			procGlobalFree.Call(h)
			freeAll()
			return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 锁定还原内存失败")
		}
		copy(unsafe.Slice((*byte)(uintptrToPointer(p)), len(data)), data)
		procGlobalUnlock.Call(h)
		hs = append(hs, prepared{format: f, handle: h, bytes: true})
	}
	for _, it := range b.handles {
		hs = append(hs, prepared{format: it.format, handle: it.handle})
	}
	b.handles = nil // 所有权已转移到 hs，避免重复释放

	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		Debugf("clipboard restore: EmptyClipboard failed")
		freeAll()
		return errors.New("E_INSERT_CLIPBOARD_RESTORE_FAILED: 清空剪贴板失败，未能还原")
	}
	var failed []string
	for _, it := range hs {
		if r, _, _ := procSetClipboardData.Call(uintptr(it.format), it.handle); r == 0 {
			Debugf("clipboard restore: SetClipboardData failed for format 0x%X", it.format)
			if it.bytes {
				procGlobalFree.Call(it.handle)
			} else {
				freeGDIHandle(it.format, it.handle)
			}
			failed = append(failed, fmt.Sprintf("0x%X", it.format))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("E_INSERT_CLIPBOARD_RESTORE_FAILED: 部分剪贴板格式未能还原（%s）", strings.Join(failed, ","))
	}
	return nil
}

func restoreIfUnchanged(b *clipboardBackup, seq uint32) error {
	if clipboardSeq() != seq {
		return errors.New("E_INSERT_CLIPBOARD_CHANGED: 剪贴板已被其它程序改写，未能还原")
	}
	return restoreClipboard(b)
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

// InsertText 整段粘贴到当前前台输入框，用完还原已备份的剪贴板格式。
//
// 仅在同一会话内备份到至少一个可还原格式（或剪贴板本为空）后才写入；
// 否则返回错误、不触碰剪贴板、不注入按键。
// restoreClipboard 参数仅为兼容调用签名保留，始终强制备份与还原。
func InsertText(text string, _ bool) error {
	if text == "" {
		return nil
	}
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	backup, ours, err := borrowClipboard(text)
	if err != nil {
		return err
	}
	time.Sleep(30 * time.Millisecond)
	target := ForegroundWindow()
	SendCtrlKey(vkV)
	// 慢速编辑器、远程桌面会在 80ms 之后才取剪贴板：按文本长度给足落定时间，
	// 且最长等 1.2s，避免还原早于目标读取导致粘出旧内容或丢字。
	settle := 120*time.Millisecond + time.Duration(min(len(text)/100, 8))*4*time.Millisecond
	waitPasteSettled(target, ours, settle, 1200*time.Millisecond)
	return restoreIfUnchanged(backup, ours)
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
