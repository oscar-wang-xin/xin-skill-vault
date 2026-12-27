//go:build windows

package agents

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// registryPATH 读取当前用户与本机系统环境变量中的 Path，并展开 %VAR%。
// 常驻桌面进程启动时的 PATH 往往早于用户后来安装的工具，补读注册表可避免漏检。
func registryPATH() []string {
	var dirs []string
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Environment`},
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	}
	for _, item := range keys {
		k, err := registry.OpenKey(item.root, item.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		value, _, err := k.GetStringValue("Path")
		_ = k.Close()
		if err != nil || value == "" {
			continue
		}
		// REG_EXPAND_SZ 由 GetStringValue 原样返回，需自行展开 %USERPROFILE% 等变量。
		expanded := os.ExpandEnv(value)
		for _, dir := range filepath.SplitList(expanded) {
			dir = strings.Trim(dir, `"`)
			// 过滤空项、相对项与展开后仍含未定义 %VAR% 的项。
			if dir != "" && filepath.IsAbs(dir) && !strings.Contains(dir, "%") {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
}
