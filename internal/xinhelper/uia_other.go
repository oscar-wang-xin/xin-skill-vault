//go:build !windows

package xinhelper

// SelectedText 在非 Windows 平台不可用。
func SelectedText() string { return "" }
