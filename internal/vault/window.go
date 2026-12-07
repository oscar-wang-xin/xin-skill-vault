package vault

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
)

// ResolveClose 处理前端关闭确认：可选记住选择，然后隐藏窗口或退出应用。
func (s *Service) ResolveClose(action string, remember bool) error {
	action = strings.TrimSpace(action)
	if action != "tray" && action != "quit" {
		return ipc.NewError(ipc.CodeInvalidArg, "关闭方式只能是托盘或退出")
	}
	if remember {
		s.cfgMu.Lock()
		cfg := s.cfg
		cfg.CloseBehavior = action
		if err := config.Save(s.paths.ConfigFile, cfg); err != nil {
			s.cfgMu.Unlock()
			return ipc.Wrap(ipc.CodeIO, "保存关闭行为失败", err)
		}
		s.cfg = cfg
		s.cfgMu.Unlock()
		s.audit("config.save", "", "", "close behavior="+action)
	}
	app := application.Get()
	if app == nil {
		return ipc.NewError(ipc.CodeNotReady, "应用尚未启动")
	}
	if action == "tray" {
		app.Hide()
		return nil
	}
	s.quitting.Store(true)
	app.Quit()
	return nil
}

// Quitting 让主进程在收到自身退出请求时放行窗口关闭事件。
func (s *Service) Quitting() bool {
	return s.quitting.Load()
}

// ReportModal 由前端在弹窗开合时调用，记录当前是否有弹窗挡住界面。
//
// 窗口关闭钩子用它把「点 × 」理解为「先关弹窗」：弹窗打开时误点窗口的 ×
// 不会直接退出程序，而是先收起最上层弹窗。前端不易区分层级，统一按「有/无」上报。
func (s *Service) ReportModal(open bool) {
	s.modalOpen.Store(open)
}

// ModalOpen 返回当前是否有弹窗打开，供窗口关闭钩子判断。
func (s *Service) ModalOpen() bool {
	return s.modalOpen.Load()
}

// CloseBehavior 返回当前关闭行为，供窗口钩子实时读取。
func (s *Service) CloseBehavior() string {
	return s.configSnapshot().CloseBehavior
}

// RequestQuit 标记主动退出并关闭应用，避免关闭钩子再次拦截。
func (s *Service) RequestQuit() {
	s.quitting.Store(true)
	if app := application.Get(); app != nil {
		app.Quit()
	}
}
