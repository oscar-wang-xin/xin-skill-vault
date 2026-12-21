//go:build !windows

package xinhelper

// SetAutoStart 非 Windows 平台的占位。
func SetAutoStart(string, bool) error { return errNotWindows }
