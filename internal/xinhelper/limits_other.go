//go:build !windows

package xinhelper

// ApplyResourceLimits 在非 Windows 平台无需设置。
func ApplyResourceLimits() {}
