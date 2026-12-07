package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"xinskillvault/internal/ipc"
)

// openInFileManager 是 openDirectory 的测试接缝：测试里替换成空实现，
// 避免真的弹出资源管理器窗口。
var openInFileManager = openDirectory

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
	return openInFileManager(target)
}

// OpenAgentDir 在系统文件管理器中打开某个 Agent 的技能目录。
// 目录会先经过 safeAgentRoot 校验，只允许本程序认可的 Agent 技能根目录，
// 避免前端传入任意路径打开。目录不存在时返回明确错误。
func (s *Service) OpenAgentDir(raw string) error {
	root, err := s.safeAgentRoot(raw)
	if err != nil {
		return ipc.Wrap(ipc.CodeInvalidArg, err.Error(), err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ipc.Wrap(ipc.CodeNotFound, "Agent 技能目录不存在", err)
	}
	return openInFileManager(root)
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
