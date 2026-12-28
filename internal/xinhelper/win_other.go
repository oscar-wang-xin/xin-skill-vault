//go:build !windows

package xinhelper

import "errors"

// 非 Windows 平台的占位：xin-helper 目前只做 Windows。
var errNotWindows = errors.New("xinhelper: 仅支持 Windows")

func GetClipboardText() string       { return "" }
func SetClipboardText(string) error  { return errNotWindows }
func InsertText(string, bool) error  { return errNotWindows }
func LeftButtonDown() bool           { return false }
func ForegroundWindow() uintptr      { return 0 }
func ActivateWindow(uintptr) bool    { return false }
func WindowProcessID(uintptr) uint32 { return 0 }
func IsConsoleWindow(uintptr) bool   { return false }

func SuppressWindowBorder(uintptr) {}

func WindowRect(uintptr) (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }
