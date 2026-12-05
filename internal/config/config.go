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
	Version              int            `json:"version"`
	PromptRoot           string         `json:"promptRoot"`
	CloseBehavior        string         `json:"closeBehavior"` // ask / tray / quit
	StartupBehavior      string         `json:"startupBehavior"`
	AutoCheckUpdate      bool           `json:"autoCheckUpdate"`
	Language             string         `json:"language"`
	Theme                string         `json:"theme"`
	FontSize             int            `json:"fontSize"`
	Density              string         `json:"density"`
	Motion               bool           `json:"motion"`
	LinkMode             string         `json:"linkMode"`         // junction / symlink
	DistributeMode       string         `json:"distributeMode"`   // link / copy
	ConflictBehavior     string         `json:"conflictBehavior"` // ask / skip / overwrite
	DriftBehavior        string         `json:"driftBehavior"`    // diff / overwrite
	IgnoreRules          string         `json:"ignoreRules"`
	BatchAbort           bool           `json:"batchAbort"`
	MarketAutoRefresh    bool           `json:"marketAutoRefresh"`
	MarketRefreshMinutes int            `json:"marketRefreshMinutes"`
	BackupDir            string         `json:"backupDir,omitempty"`
	BackupKeep           int            `json:"backupKeep,omitempty"`
	LogRetentionDays     int            `json:"logRetentionDays"`
	AgentImportMode      string         `json:"agentImportMode,omitempty"`
	DialogMode           string         `json:"dialogMode"`    // modal / backdrop
	RecommendURL         string         `json:"recommendUrl"`  // 推荐清单地址
	PromptTipsURL        string         `json:"promptTipsUrl"` // 提示词技巧清单地址
	UpdateRepo           string         `json:"updateRepo,omitempty"`
	UpdateMirrors        []string       `json:"updateMirrors,omitempty"`
	UpdateManifests      []string       `json:"updateManifests,omitempty"`
	MarketSources        []MarketSource `json:"marketSources"`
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

// DefaultRecommendURL 是内置的推荐清单地址；用户可在设置中改。
const DefaultRecommendURL = "https://xin-skill-vault-data.pages.dev/xin_skill_collect.json"

// DefaultPromptTipsURL 是内置的提示词技巧清单地址；用户可在设置中改。
const DefaultPromptTipsURL = "https://xin-skill-vault-data.pages.dev/xin_prompt_list.json"

// legacyFeedHost 是清单曾经所在的旧域名。
//
// 该地址目前仍能访问，但内容已经停止更新；留在配置里会让界面一直显示过期的清单，
// 所以读取配置时统一迁到新域名。用户自定义的其他地址不受影响。
const legacyFeedHost = "app.zhi-wo.com"

// migrateFeedURL 把旧域名的清单地址换成新的默认地址。
func migrateFeedURL(current string) string {
	if current == "" {
		return current
	}
	if !strings.Contains(current, legacyFeedHost) {
		return current
	}
	// 按文件名挑对应的新地址，未知文件回落到空串（用内置默认值）。
	switch {
	case strings.HasSuffix(current, "xin_skill_collect.json"):
		return DefaultRecommendURL
	case strings.HasSuffix(current, "xin_prompt_list.json"):
		return DefaultPromptTipsURL
	default:
		return ""
	}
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
	migratedRecommend := migrateFeedURL(cfg.RecommendURL)
	migratedTips := migrateFeedURL(cfg.PromptTipsURL)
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
