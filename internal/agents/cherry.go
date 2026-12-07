package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// cherryBootConfig 只读取 Cherry Studio 的 userData 重定位配置。
// Cherry Studio 的技能目录固定为 <userData>/Data/Skills；可变的只是 userData。
type cherryBootConfig struct {
	UserDataPaths map[string]string `json:"app.user_data_path"`
}

// CherrySkillsPath 返回 Cherry Studio 实际使用的技能目录。
// 配置缺失、损坏或目标不存在时回退到默认的 %APPDATA%/CherryStudio/Data/Skills。
func CherrySkillsPath(home, fallback string) string {
	raw, err := os.ReadFile(filepath.Join(home, ".cherrystudio", "boot-config.json"))
	if err != nil {
		return fallback
	}
	var cfg cherryBootConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fallback
	}
	keys := make([]string, 0, len(cfg.UserDataPaths))
	for key := range cfg.UserDataPaths {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		root := strings.TrimSpace(cfg.UserDataPaths[key])
		if root == "" || !filepath.IsAbs(root) {
			continue
		}
		candidate := filepath.Join(filepath.Clean(root), "Data", "Skills")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return fallback
}
