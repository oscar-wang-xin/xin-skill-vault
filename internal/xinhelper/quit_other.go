//go:build !windows

package xinhelper

// 非 Windows 平台的占位：xin-helper 目前只做 Windows。
func SignalQuit() bool             { return false }
func WaitQuit(func())              {}
func SignalVisibilityToggle() bool { return false }
func WaitVisibilityToggle(func())  {}
func SignalExpand() bool           { return false }
func WaitExpand(func())            {}
func HelperRunning() bool          { return false }
