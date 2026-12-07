//go:build windows

package fsx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// linkDir 使用 junction 或 symlink：junction 不需要管理员权限，可以指向任何
// 本地卷（可跨盘符），但不能指向 UNC 网络路径；symlink 可指向 UNC，但需要
// 开发者模式或管理员授权。
func linkDir(source, dest, kind string) error {
	if kind == "symlink" {
		return os.Symlink(source, dest)
	}
	src, err := filepath.Abs(source)
	if err != nil {
		return fmt.Errorf("resolve junction source: %w", err)
	}
	dst, err := filepath.Abs(dest)
	if err != nil {
		return fmt.Errorf("resolve junction target: %w", err)
	}
	// mklink 是 cmd 内建命令，只能经 cmd.exe 调用；参数最终会被拼进命令行，
	// 因此含 cmd 元字符的路径直接拒绝，避免被拆成额外命令。
	if unsafeForCmd(src) || unsafeForCmd(dst) {
		return fmt.Errorf("junction path contains characters that cmd would interpret: %q -> %q", src, dst)
	}
	cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", dst, src)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("create junction: %w: %s", err, string(out))
	}
	return nil
}

// unsafeForCmd 判断路径里是否含有 cmd.exe 会特殊解释的字符。
//
// 引号、&、|、<、>、^ 会让命令被拆开或改写；% 会触发变量展开，
// 换行则会截断命令。这些字符在正常目录名里要么非法、要么极不常见，
// 直接拒绝比转义更可靠——cmd 的转义规则在不同版本间并不一致。
func unsafeForCmd(path string) bool {
	if path == "" {
		return true
	}
	return strings.ContainsAny(path, "\"&|<>^%\r\n")
}
