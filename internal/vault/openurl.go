package vault

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
)

// OpenExternalURL 用系统默认浏览器打开一个 http/https 地址。
func (s *Service) OpenExternalURL(raw string) error {
	url := strings.TrimSpace(raw)
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return ipc.NewError(ipc.CodeInvalidArg, "只允许打开 http/https 地址")
	}
	if err := application.Get().Browser.OpenURL(url); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法打开系统浏览器", err)
	}
	return nil
}
