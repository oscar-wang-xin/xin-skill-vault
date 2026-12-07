package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 安装范围决定更新时该取哪个安装包。
//
// 两种包的差别不只是文件名：机器级装进 Program Files（静默安装需要提权），
// 用户级装进 %LOCALAPPDATA%\Programs（不需要提权）。
// 拿错的后果是更新后程序出现在另一个目录，旧目录残留一份。
//
// 取值必须与发布产物一致：打包脚本产出的是 -system-setup.exe 与 -user-setup.exe。
const (
	scopeMachine = "system"
	scopeUser    = "user"
)

// updateAssetName 返回与当前安装方式匹配的安装包文件名。
func updateAssetName(version string) string {
	return "xinskillvault-" + version + "-" + installScope() + "-setup.exe"
}

// installScope 判断当前程序由哪种安装包装入。
//
// 判据是程序自身所在目录：落在 %LOCALAPPDATA%\Programs 下即为用户级安装。
// 开发者直接跑 bin/ 里的可执行文件时，两种都不像，此时按机器级处理——
// 这与发布页把机器级包作为主推包的现状一致。
func installScope() string {
	exe, err := os.Executable()
	if err != nil {
		return scopeMachine
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if runtime.GOOS != "windows" {
		return scopeMachine
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return scopeMachine
	}
	return scopeFromPath(exe, local)
}

// scopeFromPath 从可执行文件路径推断安装范围，独立出来便于测试。
func scopeFromPath(exe, localAppData string) string {
	if localAppData == "" {
		return scopeMachine
	}
	perUser := filepath.Join(localAppData, "Programs")
	rel, err := filepath.Rel(perUser, exe)
	if err != nil {
		return scopeMachine
	}
	// 必须真正落在子目录里：".." 开头说明在 Program Files 一侧
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return scopeMachine
	}
	return scopeUser
}
