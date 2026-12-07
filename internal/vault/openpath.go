package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"xinskillvault/internal/ipc"
)

// OpenPath 在系统文件管理器中打开一个已知目录。
// which 只接受 skills / data / prompts，避免把任意路径暴露给前端。
func (s *Service) OpenPath(which string) error {
	var target string
	switch strings.ToLower(strings.TrimSpace(which)) {
	case "skills":
		target = s.paths.Skills
	case "data":
		target = s.paths.AppDir
	case "prompts":
		target = s.paths.ExpandPath(s.promptRoot())
	default:
		return ipc.Wrap(ipc.CodeInvalidArg, "未知目录类型", nil)
	}
	if _, err := os.Stat(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "目录不存在", err)
	}
	return openDirectory(target)
}

func openDirectory(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", filepath.Clean(path))
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法打开目录", err)
	}
	return nil
}
