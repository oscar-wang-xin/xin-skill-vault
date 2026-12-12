package vault

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
)

// PickDirectoryRequest 用来给选择器换标题；留空按分发目录处理。
type PickDirectoryRequest struct {
	Purpose string `json:"purpose,omitempty"`
}

// PickDirectory 打开系统目录选择器；取消返回空字符串。
func (s *Service) PickDirectory(req PickDirectoryRequest) (string, error) {
	title := "选择分发目录"
	switch req.Purpose {
	case "backup":
		title = "选择备份目录"
	case "import":
		title = "选择要导入的目录"
	case "prompt":
		title = "选择提示词目录"
	case "prompt-export":
		title = "选择提示词导出到哪个目录"
	case "prompt-import":
		title = "选择要导入的提示词目录"
	}
	path, err := application.Get().Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "无法打开目录选择器", err)
	}
	return path, nil
}
