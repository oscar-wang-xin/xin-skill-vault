//go:build windows

package fsx

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	canonKernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procGetLongPathNameW = canonKernel32.NewProc("GetLongPathNameW")
)

// expandShortPath 把 Windows 8.3 短名（如 C:\Users\RUNNER~1）展开为长名。
//
// GetLongPathNameW 只做名字展开，不解析 junction / 符号链接；
// 路径还不存在时它返回失败，此时从最深的已存在祖先展开，再把剩余部分接回去。
func expandShortPath(p string) string {
	if out, ok := getLongPathName(p); ok {
		return out
	}
	rest := ""
	cur := p
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
		if out, ok := getLongPathName(cur); ok {
			return filepath.Join(out, rest)
		}
	}
}

// getLongPathName 是 GetLongPathNameW 的包装；做成变量，测试里可以替换成模拟的短名映射。
var getLongPathName = getLongPathNameW

func getLongPathNameW(p string) (string, bool) {
	u16, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	n, _, _ := procGetLongPathNameW.Call(uintptr(unsafe.Pointer(u16)), 0, 0)
	if n == 0 {
		return "", false
	}
	buf := make([]uint16, n+1)
	n2, _, _ := procGetLongPathNameW.Call(uintptr(unsafe.Pointer(u16)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n2 == 0 || n2 >= uintptr(len(buf)) {
		return "", false
	}
	return windows.UTF16ToString(buf[:n2]), true
}
