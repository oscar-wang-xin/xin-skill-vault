//go:build windows

package xinhelper

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 的剪贴板只读/单写与 Unicode 键盘输入调用。
//
// 设计约束（避免影响系统其它使用）：
//   - 划词与收集只读 UI Automation 选区或只读剪贴板文本，绝不注入 Ctrl+C、
//     绝不 EmptyClipboard / SetClipboardData。
//   - 插入提示词走 KEYEVENTF_UNICODE 逐字符输入，完全不经过剪贴板。
//   - 只有用户主动点「复制」时才调用 SetClipboardText。
//   - 不安装任何全局系统钩子。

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

	procSendInput             = user32.NewProc("SendInput")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcID = user32.NewProc("GetWindowThreadProcessId")
	procGetAsyncKeyState      = user32.NewProc("GetAsyncKeyState")
	procGetClassNameW         = user32.NewProc("GetClassNameW")

	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	inputKeyboard     = 1
	keyEventfKeyUp    = 0x0002
	keyEventfUnicode  = 0x0004
	vkLButton         = 0x01
	unicodeBatchUnits = 80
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

// GetClipboardText 只读剪贴板里的 CF_UNICODETEXT；不会改动剪贴板任何内容或序列号。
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

// LeftButtonDown 读取鼠标左键当前是否按下（纯用户态 GetAsyncKeyState，无系统钩子）。
func LeftButtonDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(vkLButton)
	return uint16(r)&0x8000 != 0
}

// InsertText 通过 KEYEVENTF_UNICODE 直接把文本送到当前前台输入框。
//
// 不写剪贴板、不模拟 Ctrl+V、不备份还原剪贴板，因此用户正在使用的任何剪贴内容
// 都不会被覆盖或丢失。restoreClipboard 参数仅为兼容旧调用签名保留，不再生效。
func InsertText(text string, _ bool) error {
	if text == "" {
		return nil
	}
	units, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	// UTF16FromString 会在尾部补一个 NUL；KEYEVENTF_UNICODE 要的是纯字符序列，
	// 不能把 U+0000 也当按键发出去。
	if len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	for start := 0; start < len(units); start += unicodeBatchUnits {
		end := start + unicodeBatchUnits
		if end > len(units) {
			end = len(units)
		}
		batch := make([]input, 0, (end-start)*2)
		for _, u := range units[start:end] {
			batch = append(batch,
				input{typ: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyEventfUnicode}},
				input{typ: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyEventfUnicode | keyEventfKeyUp}},
			)
		}
		sent, _, _ := procSendInput.Call(
			uintptr(len(batch)), uintptr(unsafe.Pointer(&batch[0])), unsafe.Sizeof(input{}),
		)
		if int(sent) != len(batch) {
			return errors.New("xinhelper: 键盘输入发送失败")
		}
		if end < len(units) {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return nil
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
