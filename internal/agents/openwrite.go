package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// OpenWrite 的技能目录不是固定路径，而是由应用自己的配置决定的。
//
// 配置在 %APPDATA%/com.openwrite/OpenWrite/：
//   - shared_preferences.json —— Flutter 的偏好存储，正在使用，优先读它；
//   - config.json —— 旧配置，字段结构相同，作为兜底。
//
// 解析顺序：
//  1. flutter.ow_unified_root —— 设置里的「统一目录」，技能固定在其下 skills/；
//  2. 技能列表里各条 directoryPath 的父目录（取出现最多的那个）——
//     兼容没有统一目录设置的旧版本；
//  3. 调用方给的 fallback。
//
// 每一层都要确认目录真实存在才采用，否则继续往下找。

// openWriteSkillsDir 是技能目录相对统一目录的位置。
const openWriteSkillsDir = "skills"

// SkillsPath 返回条目实际使用的技能目录。
//
// 有些 Agent 的技能目录不写死，而是由它自己的配置决定：
//   - cherry —— Cherry Studio 的 userData 重定位；
//   - openwrite —— 统一目录设置，或技能列表里各路径的父目录。
//
// expanded 是调用方按默认路径展开后的结果，解析失败时原样返回。
func SkillsPath(entry CatalogEntry, home, expanded string) string {
	switch entry.ID {
	case "cherry":
		return CherrySkillsPath(home, expanded)
	case "openwrite":
		return OpenWriteSkillsPath(home, expanded)
	}
	return expanded
}

// OpenWriteSkillsPath 返回 OpenWrite 实际使用的技能目录。
func OpenWriteSkillsPath(home, fallback string) string {
	for _, root := range openWriteConfigRoots(home) {
		// 新格式：Flutter 偏好，键名带 flutter. 前缀。
		if file := filepath.Join(root, "shared_preferences.json"); fileExists(file) {
			if path := openWriteSkillsFromPrefs(file); path != "" {
				return path
			}
		}
		// 旧格式：应用自己的 config.json，顶层就是 skillList。
		if file := filepath.Join(root, "config.json"); fileExists(file) {
			if path := openWriteSkillsFromConfig(file); path != "" {
				return path
			}
		}
	}
	return fallback
}

// openWriteConfigRoots 返回可能的配置目录，按优先级排列。
//
// Windows 上取 %APPDATA%；其他平台按 Flutter 的习惯放到 ~/.config 下，
// 找不到对应文件时只是白跑一次 os.Stat。
func openWriteConfigRoots(home string) []string {
	out := make([]string, 0, 2)
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		out = append(out, filepath.Join(appData, "com.openwrite", "OpenWrite"))
	}
	if home != "" {
		out = append(out, filepath.Join(home, ".config", "com.openwrite", "OpenWrite"))
	}
	return out
}

// openWriteSkillsFromPrefs 从 Flutter 偏好里解析技能目录。
func openWriteSkillsFromPrefs(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var prefs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return ""
	}
	// 统一目录：技能固定在 <root>/skills。
	if unified := prefString(prefs, "flutter.ow_unified_root"); unified != "" {
		candidate := filepath.Join(unified, openWriteSkillsDir)
		if dirExists(candidate) {
			return candidate
		}
	}
	// 退回技能列表的父目录。
	return openWriteSkillsFromList(prefs["flutter.skill_list"])
}

// openWriteSkillsFromConfig 从旧版 config.json 里解析技能目录。
func openWriteSkillsFromConfig(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	if unified := prefString(cfg, "owUnifiedRoot"); unified != "" {
		candidate := filepath.Join(unified, openWriteSkillsDir)
		if dirExists(candidate) {
			return candidate
		}
	}
	return openWriteSkillsFromList(cfg["skillList"])
}

// prefString 取一个字符串值；不存在或类型不对时返回空串。
func prefString(prefs map[string]json.RawMessage, key string) string {
	raw, ok := prefs[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

// openWriteSkillsFromList 从技能列表里推算出根目录。
//
// 每条技能各记一个绝对路径，本身没有「根」的概念；把这些路径的父目录
// 统计一遍，取出现次数最多且真实存在的那个。旧版本里可能残留已失效的路径，
// 用出现次数与存在性双重过滤，避免被个别旧记录带偏。
func openWriteSkillsFromList(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	// Flutter 偏好里列表是「JSON 字符串」，旧 config.json 里是数组，两种都兼容。
	var encoded string
	if err := json.Unmarshal(raw, &encoded); err == nil {
		raw = json.RawMessage(encoded)
	}
	var list []struct {
		DirectoryPath string `json:"directoryPath"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return ""
	}
	counts := map[string]int{}
	for _, item := range list {
		dir := strings.TrimSpace(item.DirectoryPath)
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		counts[filepath.Dir(filepath.Clean(dir))]++
	}
	best, bestCount := "", 0
	for dir, count := range counts {
		if !dirExists(dir) {
			continue
		}
		// 次数相同时取字典序较大的，保证结果可复现。
		if count > bestCount || (count == bestCount && dir > best) {
			best, bestCount = dir, count
		}
	}
	return best
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
