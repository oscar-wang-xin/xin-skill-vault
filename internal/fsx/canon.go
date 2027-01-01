package fsx

import (
	"path/filepath"
	"runtime"
	"strings"
)

// CanonicalPath 把路径规范化到「比较同一位置」用的形式：
//   - 去掉 Windows 的 \\?\ 与 \??\ 前缀，再 filepath.Clean；
//   - Windows 上把 8.3 短名展开成长名（C:\Users\RUNNER~1 → C:\Users\runneradmin）。
//
// 只展开名字，不解析 junction / 符号链接——链接本身的路径仍然是链接的路径。
// 典型场景：CI runner 的 %TEMP% 是短名，而 EvalSymlinks / 对话框返回的是长名，
// 两边直接比字符串会把同一个目录判成两个。
func CanonicalPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		value = strings.TrimPrefix(value, `\\?\`)
		value = strings.TrimPrefix(value, `\??\`)
		// \\?\UNC\server\share 是 UNC 路径的长路径写法：去掉前缀后还原成 \\server\share。
		if len(value) >= 4 && strings.EqualFold(value[:4], `UNC\`) {
			value = `\\` + value[4:]
		}
	}
	value = filepath.Clean(value)
	if runtime.GOOS == "windows" && value != "." {
		value = expandShortPath(value)
	}
	return value
}
