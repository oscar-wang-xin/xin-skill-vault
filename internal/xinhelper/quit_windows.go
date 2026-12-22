//go:build windows

package xinhelper

import "golang.org/x/sys/windows"

// 命名事件（同一用户会话内）：主程序 ↔ xin-helper 的轻量信号。
//
// 事件都是「自动复位」的：等一次触发一次，不用手动清零。
const (
	quitEventName       = "Local\\xin-helper-quit"
	visibilityEventName = "Local\\xin-helper-visibility"
	expandEventName     = "Local\\xin-helper-expand"
)

func signalEvent(name string) bool {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(0x0002 /* EVENT_MODIFY_STATE */, false, n)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}

func waitEvent(name string, cb func()) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return
	}
	h, err := windows.CreateEvent(nil, 0, 0, n)
	if err != nil {
		return
	}
	go func() {
		for {
			if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil {
				return
			}
			cb()
		}
	}()
}

// SignalQuit 通知已运行的 xin-helper 退出。没有实例在跑时返回 false。
func SignalQuit() bool { return signalEvent(quitEventName) }

// WaitQuit 等「退出」信号，每次收到调用 onQuit。
func WaitQuit(onQuit func()) { waitEvent(quitEventName, onQuit) }

// SignalVisibilityToggle 让正在跑的 xin-helper 切换浮动图标的显示 / 隐藏。没在跑时返回 false。
func SignalVisibilityToggle() bool { return signalEvent(visibilityEventName) }

// WaitVisibilityToggle 等「显示 / 隐藏浮动图标」信号（主程序托盘菜单「提示词浮窗」发）。
func WaitVisibilityToggle(onToggle func()) { waitEvent(visibilityEventName, onToggle) }

// SignalExpand 让正在跑的 xin-helper 把面板展开出来（用户再次启动它时用）。没在跑时返回 false。
func SignalExpand() bool { return signalEvent(expandEventName) }

// WaitExpand 等「展开面板」信号，每次收到调用 onExpand。
func WaitExpand(onExpand func()) { waitEvent(expandEventName, onExpand) }

// HelperRunning 判断 xin-helper 是否在跑（它的「退出」事件存在就是在跑）。
func HelperRunning() bool {
	n, err := windows.UTF16PtrFromString(quitEventName)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(0x0002 /* EVENT_MODIFY_STATE */, false, n)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}
