package vault

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
)

// PickDirectory 打开系统目录选择器；取消返回空字符串。
func (s *Service) PickDirectory() (string, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("选择分发目录").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "无法打开目录选择器", err)
	}
	return path, nil
}
