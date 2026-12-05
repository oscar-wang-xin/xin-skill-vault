// Package config 读写 ~/.xin-skill-vault/config.json。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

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
	DialogMode           string         `json:"dialogMode"`   // modal / backdrop
	RecommendURL         string         `json:"recommendUrl"` // 推荐清单地址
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
