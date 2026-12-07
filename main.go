package main

import (
	"embed"
	"io"
	"log/slog"
	"os"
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
	startInTray := cfg.StartupBehavior == "tray"
	closeToTray := cfg.CloseBehavior == "tray"
	askOnClose := cfg.CloseBehavior == "ask"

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
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Show()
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

	if startInTray || closeToTray || askOnClose {
		tray := app.SystemTray.New()
		tray.SetIcon(trayIcon)
		tray.SetTooltip(version.AppName)
		menu := app.NewMenu()
		menu.Add("显示主窗口").OnClick(func(*application.Context) { window.Show() })
		menu.AddSeparator()
		menu.Add("退出").OnClick(func(*application.Context) { vaultService.RequestQuit() })
		tray.SetMenu(menu)
		tray.OnClick(func() { window.Show() })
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

	if err := app.Run(); err != nil {
		logger.Error("application exited", "error", err)
		os.Exit(1)
	}
}
