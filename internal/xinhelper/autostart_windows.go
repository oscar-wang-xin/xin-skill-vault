//go:build windows

package xinhelper

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValue  = "xin-helper"
)

// SetAutoStart 在 HKCU\...\Run 里登记或移除 xin-helper 的开机自启项。
//
// exePath 是 xin-helper.exe 的绝对路径；enabled 为 false 时删除该项（不存在也算成功）。
func SetAutoStart(exePath string, enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartRunKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enabled {
		if err := k.DeleteValue(autoStartValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	if exePath == "" {
		return errors.New("xinhelper: 缺少 xin-helper.exe 路径")
	}
	return k.SetStringValue(autoStartValue, `"`+exePath+`"`)
}
