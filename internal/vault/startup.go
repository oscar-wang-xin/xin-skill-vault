package vault

import (
	"os"
	"sync/atomic"
)

// StartupAction 本次启动带的一次性动作，给前端首屏用。
//
// 目前只有浮窗托盘「配置」拉起主程序时传的 --settings：首次返回 "settings"，前端首屏看到
// 就直接进「设置 → 浮动栏」；消费后再调用返回 ""（与注释的一次性契约一致）。
// 正常启动返回 ""。
func (s *Service) StartupAction() string {
	if s.startupActionTaken.Swap(true) {
		return ""
	}
	for _, a := range os.Args[1:] {
		if a == "--settings" {
			return "settings"
		}
	}
	return ""
}

// pendingOpenSettings 前端还没就绪时收到的「打开设置页」请求（托盘「配置」/ 第二实例 --settings）。
// 事件可能在前端注册监听之前就发了 → 前端 onMounted 里再调 TakePendingOpenSettings() 兜底。
var pendingOpenSettings atomic.Bool

// RequestOpenSettings 记下「要打开设置页」的请求（同时照常发事件作为快速路径）。
func (s *Service) RequestOpenSettings() { pendingOpenSettings.Store(true) }

// TakePendingOpenSettings 取走并清掉待处理标记。
func (s *Service) TakePendingOpenSettings() bool { return pendingOpenSettings.Swap(false) }
