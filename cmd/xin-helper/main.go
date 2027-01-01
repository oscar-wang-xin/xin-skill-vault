//go:build windows

// xin-helper：提示词浮窗（NSGo 版）。
//
// 构建：nsgo build -target windows_x64（或 go build -ldflags "-H windowsgui" ./cmd/xin-helper）。
//
// 独立于主程序的可执行文件；两边不通过 IPC：提示词库（~/.xin/prompts 的 md）与
// 置顶表（~/.xin-skill-vault/vault.db 的 prompt_pins）各自读写同一份磁盘数据，
// 浮窗配置在 ~/.xin-skill-vault/hud.json，运行状态在 ~/.xin-skill-vault/hud-status.json。
package main

import (
	_ "embed"
	"fmt"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo"
	"golang.org/x/sys/windows"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/version"
	"xinskillvault/internal/xinhelper"
)

//go:embed ui/icon.png
var iconPNG []byte

func main() {
	force := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--version":
			fmt.Println(version.AppVersion)
			return
		case "--quit":
			xinhelper.SignalQuit()
			return
		case "--force":
			force = true // 跳过 enabled 检查（手工调试时用）
		}
	}

	xinhelper.Debugf = dbg
	xinhelper.ApplyResourceLimits() // 空闲优先级 + CPU 10% / 内存 256 MiB 硬上限

	paths, pathErr := appdir.Resolve()
	if pathErr != nil {
		// 命令行可见的致命错误：一律英文常量，别再多一份要翻译的中文。
		fmt.Fprintln(os.Stderr, "xin-helper: cannot resolve app directories:", pathErr)
		os.Exit(1)
	}
	promptsRoot = paths.Prompts
	mainCfgPath = paths.ConfigFile
	if mainCfg, err := config.Load(paths.ConfigFile, paths.Prompts); err == nil {
		if mainCfg.PromptRoot != "" {
			promptsRoot = mainCfg.PromptRoot
		}
		setHelperLanguage(mainCfg.Language) // 界面语言跟着主程序的语言设置走
		mainThemeID = mainCfg.Theme         // 「跟随主程序」时用的主题（真正上色在 hud.json 读完后）
	} else {
		dbg("config.json 读失败，语言/主题先用默认值: %v", err)
	}
	cfgPath = xinhelper.ConfigPath(paths.AppDir)
	dbPath = paths.DBFile

	cfg, err := xinhelper.LoadConfig(cfgPath)
	if err != nil {
		// 配置坏了 / 读不了：不能按默认值的 enabled=false 静默退出 —— 那等于浮标凭空
		// 消失，而且 -H windowsgui 下没有任何可见输出。用默认值 + 强制 enabled 继续跑。
		// 只有「文件不存在」（默认值 + err==nil）和「明确 enabled=false」才真的别跑。
		dbg("hud.json 读失败，按 enabled=true 继续: %v", err)
		cfg = xinhelper.DefaultConfig()
		cfg.Enabled = true
	}
	storeCfg(cfg)
	// 浮窗主题：hud.json 里自己选过（theme）就用它，否则跟随主程序的主题。
	applyTheme(resolveTheme())

	// 主程序「设置 → 浮动栏」关掉之后（enabled=false）浮窗不该再跑：开机自启那条登记键
	// 是按 autoStart 写的，登录时仍会把本进程拉起来 —— 这里直接退出。
	// 主程序自己拉起的路径一定是 enabled=true；手工调试时加 --force 可跳过。
	if !cfg.Enabled && !force {
		dbg("enabled=false in %s: exit", cfgPath)
		return
	}

	// 单实例：第二个实例让位（--quit 已在上面处理）。
	if release, first := acquireSingleInstance(); !first {
		// 已有实例在跑：让它把面板展开出来（旧版 OnSecondInstance → expandPanel）。
		xinhelper.SignalExpand()
		return
	} else {
		defer release()
	}

	nsgo.Run(App)
}

// acquireSingleInstance 用命名互斥量做单实例：第一个实例返回 (release, true)；
// 已有实例在跑返回 (nil, false)。
func acquireSingleInstance() (release func(), first bool) {
	name, _ := windows.UTF16PtrFromString(`Local\xin-helper-single`)
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return nil, false
	}
	if err != nil || h == 0 {
		// 拿不到互斥量就别拦着自己：照常跑。
		return func() {}, true
	}
	return func() { _ = windows.CloseHandle(h) }, true
}

// dbg 调试日志：只有设了 XINHELPER_LOG 环境变量才写文件（排查用，平时不写）。
func dbg(format string, args ...any) {
	path := os.Getenv("XINHELPER_LOG")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}
