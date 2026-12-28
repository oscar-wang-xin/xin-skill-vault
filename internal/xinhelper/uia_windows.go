//go:build windows

package xinhelper

import (
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Windows UI Automation 只读选区。
//
// UIA 的 IUIAutomation* 接口不是 IDispatch（不能走 go-ole 的 IDispatch 调用），
// 这里按 uiautomationclient.h 的 COM vtable 顺序直接调用。索引与 IID 均来自
// Windows SDK 对应头文件，接口稳定。
//
// 全程只读：不安装系统钩子、不 SendInput、不 OpenClipboard / EmptyClipboard /
// SetClipboardData，不会影响系统输入速度或用户复制的内容。

const (
	clsidCUIAutomationStr = "{ff48dba4-60ef-4201-aa87-54103eef594e}"
	iidIUIAutomationStr   = "{30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}"
	iidTextPatternStr     = "{32eba289-3583-42c9-9c59-3b6d9a1e9b6a}"
	uiaTextPatternID      = 10014
	hresultChangedMode    = "0x80010106"
	maxSelectedTextChars  = 4096
	maxDescendants        = 128
	treeScopeDescendants  = 4
	ptrSize               = unsafe.Sizeof(uintptr(0))
)

// IUIAutomation vtable（IUnknown 0..2 之后）
const (
	vtAutomationElementFromHandle = 6
	vtAutomationElementFromPoint  = 7
	vtAutomationGetFocusedElement = 8
	vtAutomationCreateTrueCond    = 21
)

// IUIAutomationElement vtable
const (
	vtElementFindAll           = 6
	vtElementGetCurrentPattern = 16
)

// IUIAutomationTextPattern vtable
const (
	vtTextPatternGetSelection = 5
)

// IUIAutomationTextRangeArray vtable
const (
	vtRangeArrayGetLength  = 3
	vtRangeArrayGetElement = 4
)

// IUIAutomationTextRange vtable
const (
	vtRangeGetText = 12
)

var (
	procSysFreeString = windows.NewLazySystemDLL("oleaut32.dll").NewProc("SysFreeString")
	procGetCursorPos  = windows.NewLazySystemDLL("user32.dll").NewProc("GetCursorPos")
)

func vtableOf(p uintptr) uintptr {
	return *(*uintptr)(uintptrToPointer(p))
}

func vtFunc(p uintptr, index int) uintptr {
	return *(*uintptr)(uintptrToPointer(vtableOf(p) + uintptr(index)*ptrSize))
}

func comCall(fn uintptr, args ...uintptr) uintptr {
	r1, _, _ := syscall.SyscallN(fn, args...)
	return r1
}

func comOK(hr uintptr) bool {
	return int32(hr) >= 0
}

func comRelease(p uintptr) {
	if p == 0 {
		return
	}
	comCall(vtFunc(p, 2), p)
}

// SelectedText 只读当前前台焦点控件（或光标所在控件）里选中的文本。
// 读不到或不支持 UIA 时返回 ""，绝不回退到模拟 Ctrl+C 或改写剪贴板。
func SelectedText() string {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if !strings.Contains(err.Error(), hresultChangedMode) {
			return ""
		}
	} else {
		defer ole.CoUninitialize()
	}

	unk, err := ole.CreateInstance(ole.NewGUID(clsidCUIAutomationStr), ole.IID_IUnknown)
	if err != nil {
		return ""
	}
	unkPtr := uintptr(unsafe.Pointer(unk))
	defer unk.Release() // 只由 go-ole 释放一次，避免与 comRelease 双重 Release

	var automation uintptr
	hr := comCall(
		vtFunc(unkPtr, 0), unkPtr,
		uintptr(unsafe.Pointer(ole.NewGUID(iidIUIAutomationStr))), uintptr(unsafe.Pointer(&automation)),
	)
	if !comOK(hr) || automation == 0 {
		return ""
	}
	defer comRelease(automation)

	// 依次尝试：键盘焦点元素、鼠标光标所在元素、前台窗口元素。
	var roots [3]uintptr
	comCall(vtFunc(automation, vtAutomationGetFocusedElement), automation, uintptr(unsafe.Pointer(&roots[0])))
	var pt struct{ X, Y int32 }
	if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r != 0 {
		packed := uint64(uint32(pt.X)) | uint64(uint32(pt.Y))<<32
		comCall(vtFunc(automation, vtAutomationElementFromPoint), automation, uintptr(packed), uintptr(unsafe.Pointer(&roots[1])))
	}
	if fg := ForegroundWindow(); fg != 0 {
		comCall(vtFunc(automation, vtAutomationElementFromHandle), automation, fg, uintptr(unsafe.Pointer(&roots[2])))
	}
	for _, root := range roots {
		if root == 0 {
			continue
		}
		if s := selectedUnder(automation, root); s != "" {
			comRelease(root)
			return s
		}
		comRelease(root)
	}
	return ""
}

// selectedUnder 先读元素自身，再向下找支持 TextPattern 且有选区的后代。
// WinUI / 浏览器等应用的焦点元素常是外层 Pane，真正的文本编辑控件在后代里。
func selectedUnder(automation, root uintptr) string {
	if s := selectionOf(root); s != "" {
		return s
	}
	var cond uintptr
	if hr := comCall(vtFunc(automation, vtAutomationCreateTrueCond), automation, uintptr(unsafe.Pointer(&cond))); !comOK(hr) || cond == 0 {
		return ""
	}
	defer comRelease(cond)

	var arr uintptr
	hr := comCall(vtFunc(root, vtElementFindAll), root, uintptr(treeScopeDescendants), cond, uintptr(unsafe.Pointer(&arr)))
	if !comOK(hr) || arr == 0 {
		return ""
	}
	defer comRelease(arr)

	var n int32
	hr = comCall(vtFunc(arr, vtRangeArrayGetLength), arr, uintptr(unsafe.Pointer(&n)))
	if !comOK(hr) || n < 1 {
		return ""
	}
	if n > maxDescendants {
		n = maxDescendants
	}
	for i := int32(0); i < n; i++ {
		var child uintptr
		hr = comCall(vtFunc(arr, vtRangeArrayGetElement), arr, uintptr(i), uintptr(unsafe.Pointer(&child)))
		if !comOK(hr) || child == 0 {
			continue
		}
		s := selectionOf(child)
		comRelease(child)
		if s != "" {
			return s
		}
	}
	return ""
}

// selectionOf 从单个 UIA 元素读文本选区（纯只读，不触碰剪贴板）。
func selectionOf(elem uintptr) string {
	var pattern uintptr
	hr := comCall(vtFunc(elem, vtElementGetCurrentPattern), elem, uintptr(uiaTextPatternID), uintptr(unsafe.Pointer(&pattern)))
	if !comOK(hr) || pattern == 0 {
		return ""
	}
	defer comRelease(pattern)

	var arr uintptr
	hr = comCall(vtFunc(pattern, vtTextPatternGetSelection), pattern, uintptr(unsafe.Pointer(&arr)))
	if !comOK(hr) || arr == 0 {
		return ""
	}
	defer comRelease(arr)

	var length int32
	hr = comCall(vtFunc(arr, vtRangeArrayGetLength), arr, uintptr(unsafe.Pointer(&length)))
	if !comOK(hr) || length < 1 {
		return ""
	}
	var rng uintptr
	hr = comCall(vtFunc(arr, vtRangeArrayGetElement), arr, 0, uintptr(unsafe.Pointer(&rng)))
	if !comOK(hr) || rng == 0 {
		return ""
	}
	defer comRelease(rng)

	var bstr uintptr
	// 限制 UIA 分配的 BSTR 长度，避免全选大文档时撞上进程内存上限。
	hr = comCall(vtFunc(rng, vtRangeGetText), rng, uintptr(maxSelectedTextChars), uintptr(unsafe.Pointer(&bstr)))
	if !comOK(hr) || bstr == 0 {
		return ""
	}
	defer procSysFreeString.Call(bstr)

	s := windows.UTF16PtrToString((*uint16)(uintptrToPointer(bstr)))
	if r := []rune(s); len(r) > maxSelectedTextChars {
		s = string(r[:maxSelectedTextChars]) // 按字符边界截断，不产生非法 UTF-8
	}
	return s
}
