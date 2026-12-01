//go:build windows

package fsx

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// linkDir 使用 junction 或 symlink：junction 不需要管理员权限但不能跨盘符；
// symlink 可跨盘符，但需要开发者模式或管理员授权。
func linkDir(source, dest, kind string) error {
	if kind == "symlink" {
		return os.Symlink(source, dest)
	}
	cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", dest, source)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("create junction: %w: %s", err, string(out))
	}
	return nil
}
