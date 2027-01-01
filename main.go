package main

import (
	"embed"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/errmsg"
	"xinskillvault/internal/ipc"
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
			Handler:    application.AssetFileServerFS(assets),
			Middleware: promptAssetMiddleware(vaultService),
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

	// 托盘始终存在（任务栏图标 = 主程序图标）。右键菜单（Windows）：
	// 提示词浮窗（勾选）/ 划词助手（勾选）/ —— / 打开主窗口 / 配置 / —— / 退出。
	// 浮窗自己没有托盘图标，一切都从主程序图标控制。
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip(version.AppName)
	menu := app.NewMenu()
	texts := nativeTextsFor(cfg.Language) // 托盘文案跟 config.json 的 language 走（见 i18n.go）
	errmsg.SetLanguage(cfg.Language)      // 后端错误文案同口径，精确 "en" 才算英文
	var items trayItems
	if runtime.GOOS == "windows" {
		// 提示词浮窗 / 划词助手只在 Windows 可用（xin-helper 只做 Windows）：
		// 其它平台不显示这两项，免得点了没反应。
		items.float = menu.AddCheckbox(texts.PromptWindow, vaultService.HelperShown())
		items.float.OnClick(func(*application.Context) {
			vaultService.ToggleHelperVisibility()
		})
		items.word = menu.AddCheckbox(texts.SelectionHelper, vaultService.GetHelperConfig().WordHandle)
		items.word.OnClick(func(*application.Context) {
			vaultService.ToggleWordHandle()
		})
		menu.AddSeparator()
	}
	items.open = menu.Add(texts.OpenMainWindow)
	items.open.OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
	})
	items.settings = menu.Add(texts.Settings)
	items.settings.OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
		vaultService.RequestOpenSettings() // 前端还没注册监听时由它兜底
		window.EmitEvent("app:open-settings")
	})
	if runtime.GOOS == "windows" {
		menu.AddSeparator()
	}
	items.quit = menu.Add(texts.Quit)
	items.quit.OnClick(func(*application.Context) {
		vaultService.StopHelper()
		vaultService.RequestQuit()
	})
	tray.SetMenu(menu)
	tray.OnClick(func() {
		window.Show()
		window.Focus()
	})
	// 轮询：勾选跟着「设置 → 浮动栏」/ 浮窗状态走；语言变了就把托盘文案整组换掉。
	stopHelperMenuWatch := watchTrayMenu(items, vaultService)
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

	if err := app.Run(); err != nil {
		logger.Error("application exited", "error", err)
		os.Exit(1)
	}
	stopHelperMenuWatch()
}

// helperMenuWatchInterval 是托盘菜单跟设置 / 浮窗状态同步的轮询间隔。
const helperMenuWatchInterval = 2 * time.Second

// helperHealInterval 是浮窗自愈（enabled=true 但进程不在时重新拉起）的最短间隔。
const helperHealInterval = 30 * time.Second

// trayItems 是托盘菜单里需要程序化更新的项（float / word 只在 Windows 上有）。
type trayItems struct {
	float, word          *application.MenuItem
	open, settings, quit *application.MenuItem
}

// watchTrayMenu 让托盘的勾选跟设置 / 浮窗状态走，语言切换时把文案整组换掉。
//
// 设置页改开关走服务层调用（不在主线程），浮窗自己也可能改显示 / 隐藏、切语言；
// 而 wails 的 MenuItem.SetChecked / SetLabel 直接调 Win32，只能主线程调用。wails v3.1.0
// 没有导出的 App 方法能派发到主线程，但 pkg/application 导出了 InvokeSync(func()) ——
// 轮询到变化时经它送回主线程。
func watchTrayMenu(items trayItems, svc *vault.Service) (stop func()) {
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(helperMenuWatchInterval)
		defer ticker.Stop()
		lastWord, lastFloat := false, false
		if items.word != nil {
			lastWord = items.word.Checked()
		}
		if items.float != nil {
			lastFloat = items.float.Checked()
		}
		lastLang := svc.GetConfig().Language
		// 自愈冷却：以上次（假装）拉起的时刻起算 30 秒；初始为 now，避开刚好拉起、
		// 事件还没建好的启动窗口（否则会抢着再起一个实例）。
		lastHeal := time.Now()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if items.word != nil {
					if on := svc.GetHelperConfig().WordHandle; on != lastWord {
						lastWord = on
						application.InvokeSync(func() { items.word.SetChecked(on) })
					}
				}
				if items.float != nil {
					if shown := svc.HelperShown(); shown != lastFloat {
						lastFloat = shown
						application.InvokeSync(func() { items.float.SetChecked(shown) })
					}
				}
				if lang := svc.GetConfig().Language; lang != lastLang {
					lastLang = lang
					tx := nativeTextsFor(lang)
					application.InvokeSync(func() {
						if items.float != nil {
							items.float.SetLabel(tx.PromptWindow)
						}
						if items.word != nil {
							items.word.SetLabel(tx.SelectionHelper)
						}
						items.open.SetLabel(tx.OpenMainWindow)
						items.settings.SetLabel(tx.Settings)
						items.quit.SetLabel(tx.Quit)
					})
				}
				// 自愈：enabled=true 却不在跑（浮窗崩了 / 被任务管理器结束）→ 低频拉回来，
				// 免得「启用着却不见浮标」只能靠手动点托盘勾选或重启主程序。
				if time.Since(lastHeal) >= helperHealInterval && svc.HealHelperIfMissing() {
					lastHeal = time.Now()
				}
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

// hasArg 命令行参数里有没有指定的开关。
func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// promptAssetFileInfo 取附件路径与 MIME；独立出来供 main 的测试替换成临时文件。
var promptAssetFileInfo = func(svc *vault.Service, id string, thumb bool) (ipc.PromptAssetFileDTO, error) {
	return svc.PromptAssetFile(id, thumb)
}

// promptAssetMiddleware 给内嵌资源服务加一条只读路由：/__prompt-assets/<id>[?thumb=1]。
//
// 效果附件（图片 / 视频 / PDF）不经 base64 走绑定，直接流式返回文件；
// http.ServeContent 带 Range 支持，视频可以拖动进度。
func promptAssetMiddleware(svc *vault.Service) application.Middleware {
	const prefix = "/__prompt-assets/"
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}
			id := strings.TrimPrefix(r.URL.Path, prefix)
			if i := strings.IndexByte(id, '/'); i >= 0 {
				id = id[:i]
			}
			thumb := r.URL.Query().Get("thumb") == "1"
			f, err := promptAssetFileInfo(svc, id, thumb)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			file, err := os.Open(f.Path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil || info.IsDir() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", f.Mime)
			// 只让图片 / 视频 / PDF 内联展示；其他类型（html / svg 等）强制下载，
			// 避免附件被当网页在本应用源里打开执行脚本。
			if !inlinePromptAssetMime(f.Mime) {
				w.Header().Set("Content-Disposition", "attachment")
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			// 同一个 id 的内容不会变（改备注不动文件），可以放心强缓存。
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
			http.ServeContent(w, r, id, info.ModTime(), file)
		})
	}
}

// inlinePromptAssetMime 判断效果附件的 MIME 能不能在预览里内联展示（与 promptAssetKinds 的映射一致）。
func inlinePromptAssetMime(mimeType string) bool {
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp",
		"video/mp4", "video/webm", "video/quicktime", "application/pdf":
		return true
	}
	return false
}
