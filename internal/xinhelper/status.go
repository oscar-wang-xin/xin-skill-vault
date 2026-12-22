package xinhelper

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// 浮窗写回给主程序的「运行状态」（现在只有全局快捷键注册失败）。
//
// 构建方式是 -H windowsgui，stderr 无处可去：注册失败的报错原来写进 os.Stderr 就等于
// 扔掉，用户在设置页改完快捷键只能看到「按了没反应」。所以写进 AppDir/hud-status.json，
// 主程序设置页可以读出来提示；注册成功就删掉这个文件。
//
//	{"hotkeyError":"Ctrl+Alt+P"}
//
// HotkeyError 里只放**语言中立**的组合键（多个用 ", " 连起来），原因由读的一方按自己的
// 界面语言组织成句子：主程序把它塞进 settings.helper_hotkey_error 模板，浮窗自己画面板时
// 用它 + 当前语言的模板现拼。以前这里写的是浮窗那一侧**已经本地化好**的整句，于是语言
// 一切换，跨进程读到的还是旧语言的句子，主程序又套一层自己的句子 → 「Shortcut
// registration failed: Ctrl+Alt+P 没能注册（可能被别的程序占了）… (may be taken by
// another app…)」这种半中半英、语义重复的横幅。旧版本写下的整句仍能读出来（同一个字段、
// 同一个类型），只是会原样嵌进主程序模板里 —— 浮窗下次启动/改语言时会用新格式覆盖。
const StatusFileName = "hud-status.json"

// Status 对应 hud-status.json。
type Status struct {
	// HotkeyError 非空 = 有快捷键没注册上；内容是与界面语言无关的组合键。
	HotkeyError string `json:"hotkeyError,omitempty"`
	// Hidden 浮窗现在是否被藏起来了（不显示）。主程序托盘「提示词浮窗」的勾选看它：
	// 进程在跑且 Hidden=false 才算「显示中」。
	Hidden bool `json:"hidden,omitempty"`
}

// StatusPath 返回给定应用数据目录下的 hud-status.json 路径。
func StatusPath(appDir string) string { return filepath.Join(appDir, StatusFileName) }

// LoadStatus 读 hud-status.json；文件不存在或坏了都返回零值（= 一切正常）。
func LoadStatus(path string) Status {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Status{}
	}
	var s Status
	if err := json.Unmarshal(raw, &s); err != nil {
		return Status{}
	}
	return s
}

// SaveStatus 写 hud-status.json（原子写）。
//
// 全部字段都是零值（没有热键错误、浮窗也没被藏起来）= 一切正常：直接把文件删掉，
// 主程序看不到残留的状态。
func SaveStatus(path string, s Status) error {
	if s.HotkeyError == "" && !s.Hidden {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}
