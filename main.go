package main

import (
	"embed"
	"io"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/logs"
	"xinskillvault/internal/vault"
	"xinskillvault/internal/version"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var trayIcon []byte

func main() {
	paths, pathErr := appdir.Resolve()
	cfg := config.Default("")
	var configErr error
	var pruneErr error
	if pathErr == nil {
		if err := paths.EnsureAppDirs(); err != nil {
			configErr = err
		}
		cfg = config.Default(paths.Prompts)
		if loaded, err := config.Load(paths.ConfigFile, paths.Prompts); err == nil {
			cfg = loaded
		} else {
			configErr = err
			if _, statErr := os.Stat(paths.ConfigFile); statErr == nil {
				backup := paths.ConfigFile + ".corrupt-" + time.Now().Format("20060102-150405")
				_ = os.Rename(paths.ConfigFile, backup)
			}
		}
		if configErr == nil {
			if _, err := logs.Prune(logs.Dir(paths), cfg.LogRetentionDays, time.Now()); err != nil {
				pruneErr = err
			}
		}
	}

	logWriter := io.Writer(os.Stdout)
	var handler slog.Handler = slog.NewTextHandler(logWriter, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	if pathErr == nil {
		base := slog.NewTextHandler(logs.TeeWriter{
			Primary:   &logs.DailyWriter{Dir: logs.Dir(paths)},
			Secondary: os.Stdout,
		}, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})
		handler = logs.NewErrorHandler(base, logs.Dir(paths))
	}
	logger := slog.New(handler)
	slog.SetDefault(logger)
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Error("panic recovered", "panic", recovered, "stack", string(debug.Stack()))
			os.Exit(1)
		}
	}()
	logger.Info("starting", "version", version.AppVersion)
	if configErr != nil {
		logger.Error("startup initialization failed", "error", configErr)
	}
	if pruneErr != nil {
		logger.Warn("prune old logs failed", "error", pruneErr)
	}
	// 浮窗托盘「打开主窗口 / 配置」会再拉起本程序：--show 强制把窗口摆出来（即使开了
	// 「启动时最小化到托盘」），--settings 另外直达「设置 → 浮动栏」。
	showOnStart := hasArg(os.Args[1:], "--show") || hasArg(os.Args[1:], "--settings")
	startInTray := cfg.StartupBehavior == "tray" && !showOnStart

	var mainWindow *application.WebviewWindow
	vaultService := vault.NewService()

	app := application.New(application.Options{
		Name:        version.AppName,
		Description: "Local-first skill vault for AI agents",
		Logger:      logger,
		LogLevel:    slog.LevelInfo,
		Services: []application.Service{
			application.NewService(vaultService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Flags: map[string]any{
			"version": version.AppVersion,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "app.zhi-wo.com.xin.skillvault",
			ExitCode: 0,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Show()
					mainWindow.Focus()
					// 浮窗托盘「配置」：第二个实例带 --settings 来，把窗口叫出来再跳设置页
					if hasArg(data.Args, "--settings") {
						vaultService.RequestOpenSettings() // 前端还没注册监听时由它兜底
						mainWindow.EmitEvent("app:open-settings")
					}
				}
			},
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            version.AppName,
		Width:            1280,
		Height:           820,
		MinWidth:         480,
		MinHeight:        640,
		Hidden:           startInTray,
		BackgroundColour: application.NewRGB(246, 247, 248),
		URL:              "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 44,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})
	mainWindow = window

	// 托盘始终存在（任务栏图标 = 主程序图标）。右键菜单：退出 /
	// 提示词助手 - 显示/隐藏 / 划词助手 - 开|关 / 打开主窗口 / 配置。
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip(version.AppName)
	menu := app.NewMenu()
	menu.Add("退出").OnClick(func(*application.Context) {
		vaultService.StopHelper()
		vaultService.RequestQuit()
	})
	// 提示词助手 / 划词助手只在 Windows 可用（xin-helper 只做 Windows）：
	// 其它平台不显示这两项，免得点了没反应。
	var wordItem *application.MenuItem
	if runtime.GOOS == "windows" {
		menu.Add("提示词助手 - 显示/隐藏").OnClick(func(*application.Context) {
			vaultService.ToggleHelperVisibility()
		})
		wordItem = menu.Add(wordMenuLabel(vaultService.GetHelperConfig().WordHandle))
		wordItem.OnClick(func(ctx *application.Context) {
			on := vaultService.ToggleWordHandle()
			ctx.ClickedMenuItem().SetLabel(wordMenuLabel(on))
		})
	}
	menu.Add("打开主窗口").OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
	})
	menu.Add("配置").OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
		vaultService.RequestOpenSettings() // 前端还没注册监听时由它兜底
		window.EmitEvent("app:open-settings")
	})
	tray.SetMenu(menu)
	tray.OnClick(func() {
		window.Show()
		window.Focus()
	})
	// 「设置 → 浮动栏」里改了划词把手开关时，托盘菜单的文字跟着变（经 InvokeSync 在主线程改）。
	stopWordMenuWatch := func() {}
	if wordItem != nil {
		stopWordMenuWatch = watchWordHandleMenu(wordItem, vaultService)
	}
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		// 前端确认“退出”后放行关闭事件，避免再次弹窗。
		if vaultService.Quitting() {
			return
		}
		// 有弹窗挡在前面时，窗口的 × 只关最上层弹窗。
		// 用户容易把窗口关闭按钮当成「关闭弹窗」，这一步避免直接退出程序。
		if vaultService.ModalOpen() {
			event.Cancel()
			window.EmitEvent("app:close-modal")
			return
		}
		// 启用了提示词浮窗：点 × 只收进托盘（主程序常驻，由托盘继续管浮窗）——
		// 这时「关闭时缩小到托盘 / 直接退出」的选项不生效。
		if vaultService.HelperEnabled() {
			event.Cancel()
			window.Hide()
			return
		}
		switch vaultService.CloseBehavior() {
		case "quit":
			return
		case "tray":
			event.Cancel()
			window.Hide()
		default:
			event.Cancel()
			window.EmitEvent("app:close-request")
		}
	})

	// 启动时：hud.json 里 enabled=true 就把 xin-helper 拉起来
	vaultService.StartHelperOnBoot()

	if err := app.Run(); err != nil {
		logger.Error("application exited", "error", err)
		os.Exit(1)
	}
	stopWordMenuWatch()
}

// wordMenuWatchInterval 是托盘菜单跟设置同步的轮询间隔。
const wordMenuWatchInterval = 2 * time.Second

// watchWordHandleMenu 让托盘菜单「划词助手」的文字跟着设置里的开关变。
//
// 设置页改开关走服务层调用（不在主线程），而 wails 的 MenuItem.SetLabel 直接调
// Win32 SetMenuItemInfo，只能主线程调用。wails v3.1.0 没有导出的 App 方法能派发到主线程，
// 但 pkg/application 导出了 InvokeSync(func()) —— 轮询到变化时经它把 SetLabel 送回主线程。
func watchWordHandleMenu(item *application.MenuItem, svc *vault.Service) (stop func()) {
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(wordMenuWatchInterval)
		defer ticker.Stop()
		last := svc.GetHelperConfig().WordHandle
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				on := svc.GetHelperConfig().WordHandle
				if on == last {
					continue
				}
				last = on
				label := wordMenuLabel(on)
				application.InvokeSync(func() { item.SetLabel(label) })
			}
		}
	}()
	return func() {
		close(done)
		// 等 goroutine 收尾，但别被「正卡在 InvokeSync」拖死（主循环已经结束时最多等 500ms）。
		select {
		case <-stopped:
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// wordMenuLabel 托盘菜单「划词助手」的显示文字。
func wordMenuLabel(on bool) string {
	if on {
		return "划词助手 - 开"
	}
	return "划词助手 - 关"
}

// hasArg 命令行参数里有没有指定的开关。
func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
