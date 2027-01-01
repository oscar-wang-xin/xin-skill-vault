//go:build !windows

package fsx

// expandShortPath 在非 Windows 平台没有 8.3 短名，原样返回。
func expandShortPath(p string) string { return p }
