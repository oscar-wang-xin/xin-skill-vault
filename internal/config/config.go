// Package config 读写 ~/.xin-skill-vault/config.json。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/fsx"
)

// Version 是配置结构版本；新增字段时 +1，加载时做兼容。
const Version = 1

type Config struct {
	Version              int    `json:"version"`
	PromptRoot           string `json:"promptRoot"`
	CloseBehavior        string `json:"closeBehavior"` // ask / tray / quit
	StartupBehavior      string `json:"startupBehavior"`
	AutoCheckUpdate      bool   `json:"autoCheckUpdate"`
	Language             string `json:"language"`
	Theme                string `json:"theme"`
	FontSize             int    `json:"fontSize"`
	Density              string `json:"density"`
	Motion               bool   `json:"motion"`
	LinkMode             string `json:"linkMode"`         // junction / symlink
	DistributeMode       string `json:"distributeMode"`   // link / copy
	ConflictBehavior     string `json:"conflictBehavior"` // ask / skip / overwrite
	DriftBehavior        string `json:"driftBehavior"`    // diff / overwrite
	IgnoreRules          string `json:"ignoreRules"`
	BatchAbort           bool   `json:"batchAbort"`
	MarketAutoRefresh    bool   `json:"marketAutoRefresh"`
	MarketRefreshMinutes int    `json:"marketRefreshMinutes"`
	BackupDir            string `json:"backupDir,omitempty"`
	BackupKeep           int    `json:"backupKeep,omitempty"`
	// AutoBackupDaily：每天首次启动时自动备份一份到 BackupDir。
	AutoBackupDaily  bool `json:"autoBackupDaily"`
	LogRetentionDays int  `json:"logRetentionDays"`
	// TrashRetentionDays：回收站保留天数，0 表示永久保留。
	TrashRetentionDays int    `json:"trashRetentionDays"`
	AgentImportMode    string `json:"agentImportMode,omitempty"`
	DialogMode         string `json:"dialogMode"`        // modal / backdrop
	RecommendURL       string `json:"recommendUrl"`      // 推荐清单地址
	PromptTipsURL      string `json:"promptTipsUrl"`     // 提示词技巧清单地址
	DisableRecommend   bool   `json:"disableRecommend"`  // 关闭资源 → 推荐
	DisablePromptTips  bool   `json:"disablePromptTips"` // 关闭提示词 → 技巧
	// MCPAllowWrite 打开后，MCP server 才会暴露 save_prompt / update_prompt_meta 两个写工具。
	// 默认 false：MCP 不写用户的提示词库，除非用户明确授权。
	MCPAllowWrite   bool           `json:"mcpAllowWrite"`
	UpdateRepo      string         `json:"updateRepo,omitempty"`
	UpdateMirrors   []string       `json:"updateMirrors,omitempty"`
	UpdateManifests []string       `json:"updateManifests,omitempty"`
	MarketSources   []MarketSource `json:"marketSources"`
}

// MarketSource 是用户配置的市场源。
type MarketSource struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Kind     string `json:"kind"` // json / skills.sh
	Enabled  bool   `json:"enabled"`
	Priority int    `json:"priority"`
	LastSync string `json:"lastSync,omitempty"`
}

// DefaultRecommendURL 是官方安装包内置的推荐清单地址。
//
// 源码里为空：公开仓不携带真实地址。官方打包前由
// internal/config/private_feeds.go（不入库）通过 init 注入；
// 从源码自行构建时保持为空，用户在设置里填写自己的清单地址。
var DefaultRecommendURL = ""

// DefaultPromptTipsURL 同上，对应「提示词 → 技巧」的清单。
var DefaultPromptTipsURL = ""

// legacyFeedHost 是清单曾经所在的旧域名。
//
// 该地址目前仍能访问，但内容已经停止更新；留在配置里会让界面一直显示过期的清单，
// 所以读取配置时统一迁到新域名。用户自定义的其他地址不受影响。
const legacyFeedHost = "app.zhi-wo.com"

// migrateFeedURL 把旧域名的清单地址换成当前构建的默认地址。
//
// 只按域名判断：旧域名的清单已经停更，无论指向哪个文件都回落到内置默认值。
// 这样迁移逻辑不需要知道具体的清单文件名。
func migrateFeedURL(current, fallback string) string {
	if current == "" || !strings.Contains(current, legacyFeedHost) {
		return current
	}
	return fallback
}

// Default 返回默认配置；promptRoot 由调用方传入（~/.xin/prompts）。
func Default(promptRoot string) Config {
	return Config{
		Version:              Version,
		PromptRoot:           promptRoot,
		CloseBehavior:        "ask",
		StartupBehavior:      "window",
		AutoCheckUpdate:      true,
		Language:             "zh-CN",
		Theme:                "mech-gray",
		FontSize:             13,
		Density:              "cozy",
		Motion:               true,
		LinkMode:             "junction",
		DistributeMode:       "link",
		ConflictBehavior:     "ask",
		DriftBehavior:        "diff",
		IgnoreRules:          ".git, node_modules, .DS_Store, .disabled-*",
		BatchAbort:           false,
		MarketAutoRefresh:    true,
		MarketRefreshMinutes: 30,
		BackupKeep:           10,
		LogRetentionDays:     3,
		AgentImportMode:      "ask",
		DialogMode:           "modal",
		RecommendURL:         DefaultRecommendURL,
		PromptTipsURL:        DefaultPromptTipsURL,
		MarketSources: []MarketSource{{
			ID:       "skills-sh",
			Name:     "skills.sh",
			URL:      "https://www.skills.sh/",
			Kind:     "skills.sh",
			Enabled:  true,
			Priority: 1,
		}},
	}
}

// Load 读取配置；文件不存在时返回默认值，不写盘。
func Load(path string, promptRoot string) (Config, error) {
	cfg := Default(promptRoot)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Default(promptRoot), fmt.Errorf("parse config: %w", err)
	}
	if cfg.Version == 0 {
		cfg.Version = Version
	}
	// 清单地址换过域名：旧地址仍能访问但内容早已停止更新，
	// 升级时自动把旧域名迁到新域名，避免用户一直看到过期的清单。
	// 迁移后立即回写，否则磁盘上会一直留着旧地址。
	migratedRecommend := migrateFeedURL(cfg.RecommendURL, DefaultRecommendURL)
	migratedTips := migrateFeedURL(cfg.PromptTipsURL, DefaultPromptTipsURL)
	if migratedRecommend != cfg.RecommendURL || migratedTips != cfg.PromptTipsURL {
		cfg.RecommendURL = migratedRecommend
		cfg.PromptTipsURL = migratedTips
		if saveErr := Save(path, cfg); saveErr != nil {
			// 回写失败不影响本次运行：内存里已是新地址。
			return cfg, nil
		}
	}
	if cfg.PromptRoot == "" {
		cfg.PromptRoot = promptRoot
	}
	if cfg.LinkMode != "symlink" {
		cfg.LinkMode = "junction"
	}
	if cfg.DistributeMode != "copy" {
		cfg.DistributeMode = "link"
	}
	if cfg.ConflictBehavior == "" {
		cfg.ConflictBehavior = "ask"
	}
	if cfg.DriftBehavior == "" {
		cfg.DriftBehavior = "diff"
	}
	if cfg.IgnoreRules == "" {
		cfg.IgnoreRules = ".git, node_modules, .DS_Store, .disabled-*"
	}
	if cfg.BackupKeep <= 0 {
		cfg.BackupKeep = 10
	}
	if cfg.LogRetentionDays < 1 {
		cfg.LogRetentionDays = 3
	} else if cfg.LogRetentionDays > 30 {
		cfg.LogRetentionDays = 30
	}
	// 0 = 永久保留；上限一年，避免写错成几万天。
	if cfg.TrashRetentionDays < 0 {
		cfg.TrashRetentionDays = 0
	} else if cfg.TrashRetentionDays > 365 {
		cfg.TrashRetentionDays = 365
	}
	if cfg.AgentImportMode != "keep" && cfg.AgentImportMode != "link" {
		cfg.AgentImportMode = "ask"
	}
	if cfg.DialogMode != "backdrop" {
		cfg.DialogMode = "modal"
	}
	return cfg, nil
}

// Save 原子写配置。
func Save(path string, cfg Config) error {
	if cfg.Version == 0 {
		cfg.Version = Version
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, data, 0o600)
}
