package vault

import (
	"log/slog"
	"strings"
	"time"

	"xinskillvault/internal/config"
	"xinskillvault/internal/errmsg"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/logs"
)

// GetConfig 返回设置页需要的配置。
func (s *Service) GetConfig() ipc.AppConfigDTO {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return configDTO(s.cfg)
}

func (s *Service) configSnapshot() config.Config {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	cfg := s.cfg
	cfg.UpdateMirrors = append([]string(nil), cfg.UpdateMirrors...)
	cfg.UpdateManifests = append([]string(nil), cfg.UpdateManifests...)
	cfg.MarketSources = append([]config.MarketSource(nil), cfg.MarketSources...)
	return cfg
}

func configDTO(c config.Config) ipc.AppConfigDTO {
	return ipc.AppConfigDTO{
		PromptRoot: c.PromptRoot, Language: c.Language,
		StartupBehavior: c.StartupBehavior, CloseBehavior: c.CloseBehavior,
		AutoCheckUpdate: c.AutoCheckUpdate, Theme: c.Theme, FontSize: c.FontSize,
		Density: c.Density, Motion: c.Motion, LinkMode: linkModeOf(c.LinkMode),
		DistributeMode: c.DistributeMode, ConflictBehavior: c.ConflictBehavior,
		DriftBehavior: c.DriftBehavior, IgnoreRules: c.IgnoreRules, BatchAbort: c.BatchAbort,
		MarketAutoRefresh: c.MarketAutoRefresh, MarketRefreshMinutes: c.MarketRefreshMinutes,
		BackupDir: c.BackupDir, BackupKeep: c.BackupKeep, AutoBackupDaily: c.AutoBackupDaily,
		LogRetentionDays:   c.LogRetentionDays,
		TrashRetentionDays: c.TrashRetentionDays,
		AgentImportMode:    c.AgentImportMode, DialogMode: c.DialogMode,
		RecommendURL: c.RecommendURL, PromptTipsURL: c.PromptTipsURL,
		DisableRecommend: c.DisableRecommend, DisablePromptTips: c.DisablePromptTips,
		MCPAllowWrite: c.MCPAllowWrite,
		UpdateRepo:    c.UpdateRepo,
		UpdateMirrors: append([]string{}, c.UpdateMirrors...), UpdateManifests: append([]string{}, c.UpdateManifests...),
	}
}

func linkModeOf(mode string) string {
	if mode == "symlink" {
		return "symlink"
	}
	return "junction"
}

// DefaultPromptRoot 返回默认提示词目录的绝对路径。
func (s *Service) DefaultPromptRoot() string {
	return s.paths.Prompts
}

// SaveConfig 校验并原子保存设置；只更新已知字段。
func (s *Service) SaveConfig(req ipc.AppConfigDTO) (ipc.AppConfigDTO, error) {
	s.beginOp()
	defer s.endOp()
	s.cfgMu.Lock()
	locked := true
	defer func() {
		if locked {
			s.cfgMu.Unlock()
		}
	}()
	cfg := s.cfg
	oldMarketAuto, oldMarketMinutes := cfg.MarketAutoRefresh, cfg.MarketRefreshMinutes
	if root := strings.TrimSpace(req.PromptRoot); root != "" {
		if _, err := safePromptRoot(s.paths, root, false); err != nil {
			return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, err.Error())
		}
		cfg.PromptRoot = root
	}
	if req.Language != "" {
		cfg.Language = req.Language
	}
	if req.StartupBehavior == "tray" || req.StartupBehavior == "window" {
		cfg.StartupBehavior = req.StartupBehavior
	}
	if req.CloseBehavior == "ask" || req.CloseBehavior == "tray" || req.CloseBehavior == "quit" {
		cfg.CloseBehavior = req.CloseBehavior
	}
	cfg.AutoCheckUpdate = req.AutoCheckUpdate
	if req.Theme != "" {
		cfg.Theme = req.Theme
	}
	if req.FontSize >= 12 && req.FontSize <= 14 {
		cfg.FontSize = req.FontSize
	}
	if req.Density == "compact" || req.Density == "cozy" || req.Density == "roomy" {
		cfg.Density = req.Density
	}
	cfg.Motion = req.Motion
	if req.LinkMode == "symlink" || req.LinkMode == "junction" {
		cfg.LinkMode = req.LinkMode
	}
	if req.DistributeMode == "copy" {
		cfg.DistributeMode = "copy"
	} else {
		cfg.DistributeMode = "link"
	}
	if req.ConflictBehavior == "skip" || req.ConflictBehavior == "overwrite" {
		cfg.ConflictBehavior = req.ConflictBehavior
	} else {
		cfg.ConflictBehavior = "ask"
	}
	if req.DriftBehavior == "overwrite" {
		cfg.DriftBehavior = "overwrite"
	} else {
		cfg.DriftBehavior = "diff"
	}
	cfg.IgnoreRules = strings.TrimSpace(req.IgnoreRules)
	if cfg.IgnoreRules == "" {
		cfg.IgnoreRules = ".git, node_modules, .DS_Store, .disabled-*"
	}
	cfg.BatchAbort = req.BatchAbort
	// 兼容旧版前端：未携带刷新间隔时保留已保存的值。
	if req.MarketRefreshMinutes > 0 {
		cfg.MarketRefreshMinutes = normalizeMarketRefreshMinutes(req.MarketRefreshMinutes)
		cfg.MarketAutoRefresh = req.MarketAutoRefresh
	}
	cfg.BackupDir = strings.TrimSpace(req.BackupDir)
	cfg.AutoBackupDaily = req.AutoBackupDaily
	if req.BackupKeep >= 1 && req.BackupKeep <= 100 {
		cfg.BackupKeep = req.BackupKeep
	}
	// 兼容旧版前端：未携带日志保留天数时保留已保存的值。
	if req.LogRetentionDays > 0 {
		cfg.LogRetentionDays = logs.NormalizeRetention(req.LogRetentionDays)
	}
	// 回收站保留天数：0 是合法值（永久保留）；负数或超过一年按非法值忽略。
	if req.TrashRetentionDays >= 0 && req.TrashRetentionDays <= 365 {
		cfg.TrashRetentionDays = req.TrashRetentionDays
	}
	if req.AgentImportMode == "keep" || req.AgentImportMode == "link" || req.AgentImportMode == "ask" {
		cfg.AgentImportMode = req.AgentImportMode
	}
	if req.DialogMode == "modal" || req.DialogMode == "backdrop" {
		cfg.DialogMode = req.DialogMode
	}
	if value := strings.TrimSpace(req.RecommendURL); value == "" {
		cfg.RecommendURL = ""
	} else if strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") {
		cfg.RecommendURL = value
	} else {
		return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, "推荐清单地址必须是 HTTP(S)")
	}
	if value := strings.TrimSpace(req.PromptTipsURL); value == "" {
		cfg.PromptTipsURL = ""
	} else if strings.EqualFold(value, "off") || strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") {
		cfg.PromptTipsURL = value
	} else {
		return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, "技巧清单地址必须是 HTTP(S)，或填 off 关闭")
	}
	if value := strings.TrimSpace(req.UpdateRepo); value == "" || validUpdateRepo(value) {
		cfg.UpdateRepo = value
	} else {
		return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, "更新仓库格式应为 owner/repo")
	}
	cfg.DisableRecommend = req.DisableRecommend
	cfg.DisablePromptTips = req.DisablePromptTips
	cfg.MCPAllowWrite = req.MCPAllowWrite
	cfg.UpdateMirrors = normalizeUpdateURLs(req.UpdateMirrors)
	cfg.UpdateManifests = normalizeUpdateURLs(req.UpdateManifests)
	for _, value := range cfg.UpdateMirrors {
		if value != "" && !validUpdateMirror(value) {
			return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, "更新加速源必须是 HTTPS 地址（可用 {url} 占位）")
		}
	}
	for _, value := range cfg.UpdateManifests {
		if value != "" && !isUpdateURL(value) {
			return ipc.AppConfigDTO{}, ipc.NewError(ipc.CodeInvalidArg, "自定义更新清单必须是 HTTPS 地址")
		}
	}

	if err := config.Save(s.paths.ConfigFile, cfg); err != nil {
		return ipc.AppConfigDTO{}, ipc.Wrap(ipc.CodeIO, "保存设置失败", err)
	}
	s.cfg = cfg
	errmsg.SetLanguage(cfg.Language) // 语言切换后，后续 Go 错误文案同口径
	changed := oldMarketAuto != cfg.MarketAutoRefresh || oldMarketMinutes != cfg.MarketRefreshMinutes
	s.cfgMu.Unlock()
	locked = false
	if changed {
		s.restartMarketBackground(!oldMarketAuto && cfg.MarketAutoRefresh)
	}
	if _, err := logs.Prune(logs.Dir(s.paths), cfg.LogRetentionDays, time.Now()); err != nil {
		slog.Warn("prune logs failed", "error", err)
	}
	s.audit("config.save", "", "", "settings updated")
	return configDTO(cfg), nil
}

func normalizeMarketRefreshMinutes(value int) int {
	if value < 5 {
		return 5
	}
	if value > 24*60 {
		return 24 * 60
	}
	return value
}

func validUpdateMirror(value string) bool {
	return isUpdateURL(strings.ReplaceAll(value, "{url}", "https://example.com/release"))
}

func validUpdateRepo(value string) bool {
	parts := strings.Split(value, "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, " \t\r\n?#") {
			return false
		}
	}
	return true
}

func normalizeUpdateURLs(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
