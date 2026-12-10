package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// DiscoveredDir 是主动扫描发现的一个技能目录。
type DiscoveredDir struct {
	// Path 是技能目录的绝对路径。
	Path string `json:"path"`
	// Root 是它所属 Agent 的配置根，用于展示与命名。
	Root string `json:"root"`
	// Count 是目录里形如技能的条目数量（含 SKILL.md 的子目录）。
	Count int `json:"count"`
	// Sample 是前几个技能名，供确认时辨认。
	Sample []string `json:"sample"`
}

// 容器型目录名：它们只是中间层，不是 Agent 自己的名字。
// 例如 ~/.gemini/config/skills 属于 Gemini；~/.pi/agent/skills 属于 pi。
var containerDirs = map[string]bool{
	"agent": true, "config": true, "data": true, "settings": true,
	"skills": true, "library": true, "userdata": true, "user data": true,
}

// Named 用配置根给出一个可读名字。
//
// 逐级向上跳过容器型目录：~/.gemini/config → gemini，~/.pi/agent → pi。
// 全是容器层时退回技能目录名。
func (d DiscoveredDir) Named() string {
	dir := filepath.Clean(d.Root)
	for {
		base := filepath.Base(dir)
		if base == "" || base == "." || base == string(filepath.Separator) {
			break
		}
		if !containerDirs[strings.ToLower(base)] {
			return strings.TrimPrefix(base, ".")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return strings.TrimPrefix(filepath.Base(d.Path), ".")
}

// skipDirs 是不可能放 Agent 配置的重目录，枚举候选根时跳过。
var skipDirs = map[string]bool{
	"node_modules": true, ".git": true, "cache": true, "caches": true,
	"logs": true, "tmp": true, "temp": true, "crashpad": true,
	"cachestorage": true, "gpucache": true, "dawncache": true,
	"service worker": true, "blob_storage": true, "code cache": true,
	"sessions": true, "prompts": true, "extensions": true,
	"packages": true, "npm": true, "dist": true, "bin": true, "lib": true,
	"appdata": true, // Windows 的三个 AppData 各自单独扫，避免重复
}

// listDirs 返回目录下的子目录名，按名字排除重目录。
func listDirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if skipDirs[strings.ToLower(name)] {
			continue
		}
		out = append(out, name)
	}
	return out
}

// looksLikeSkillDir 报告目录是否像技能目录：至少有一个子目录带 SKILL.md。
// 返回命中的技能名（最多 limit 个）与总数。
func looksLikeSkillDir(dir string, limit int) ([]string, int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0
	}
	names := make([]string, 0, limit)
	total := 0
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		// 含 SKILL.md 才算技能；目录项本身可以是链接。
		skillFile := filepath.Join(dir, entry.Name(), "SKILL.md")
		if info, err := os.Stat(skillFile); err != nil || info.IsDir() {
			continue
		}
		total++
		if len(names) < limit {
			names = append(names, entry.Name())
		}
	}
	return names, total
}

// candidateRoots 枚举可能是 Agent 配置根的目录。
//
// 技能目录几乎都叫 skills 或 library，直接挂在配置根下面。所以不必递归整棵树，
// 只枚举「可能成为配置根」的两级目录，再逐个检查其 skills 子目录即可：
//   - 家目录一级：~/.claude、~/.codex、~/.agents…
//   - 家目录二级：~/.config/opencode、~/.pi/agent（容器型布局）
//   - Windows 的 %APPDATA% 与 %LOCALAPPDATA% 一到二级：CherryStudio/Data…
func candidateRoots(home string) []string {
	roots := make([]string, 0, 256)
	add := func(dir string) {
		if dir != "" {
			roots = append(roots, dir)
		}
	}

	// 家目录一到二级
	for _, first := range listDirs(home) {
		base := filepath.Join(home, first)
		add(base)
		for _, second := range listDirs(base) {
			add(filepath.Join(base, second))
		}
	}

	if runtime.GOOS == "windows" {
		for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
			dir := os.Getenv(env)
			if dir == "" {
				continue
			}
			for _, first := range listDirs(dir) {
				base := filepath.Join(dir, first)
				add(base)
				for _, second := range listDirs(base) {
					add(filepath.Join(base, second))
				}
			}
		}
	}
	return roots
}

// Discover 扫描本机常见位置，返回形如 Agent 技能目录的路径。
//
// 结果按路径排序，不保证是清单内的 Agent：这一层只负责「找出本机有哪些技能目录」，
// 是否已收录由调用方与清单比对。
func Discover(home string) []DiscoveredDir {
	return DiscoverSkipping(home)
}

// DiscoverSkipping 与 Discover 相同，但排除给定路径。
//
// 应用自己的技能库（~/.xin/skills）必须排除：它是分发源，不是 Agent 目录。
func DiscoverSkipping(home string, skip ...string) []DiscoveredDir {
	return discoverIn(candidateRoots(home), skip...)
}

// discoverIn 在给定候选根上执行扫描；拆出来便于测试注入临时目录。
//
// skip 里的路径不参与发现：应用自己的技能库与应用数据目录不能当成 Agent，
// 否则用户会把技能库再套一层当成 Agent 目录。
func discoverIn(roots []string, skip ...string) []DiscoveredDir {
	seen := make(map[string]bool)
	out := make([]DiscoveredDir, 0, 32)

	blocked := make(map[string]bool, len(skip))
	for _, path := range skip {
		if path != "" {
			blocked[filepath.Clean(path)] = true
		}
	}

	for _, root := range roots {
		for _, name := range []string{"skills", "library"} {
			dir := filepath.Join(root, name)
			if blocked[filepath.Clean(dir)] {
				continue
			}
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				continue
			}
			if seen[dir] {
				continue
			}
			sample, count := looksLikeSkillDir(dir, 4)
			if count == 0 {
				continue
			}
			seen[dir] = true
			out = append(out, DiscoveredDir{Path: dir, Root: root, Count: count, Sample: sample})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// KnownPaths 返回清单里登记的全部技能目录（已展开、已清理）。
func KnownPaths(expand func(string) string) map[string]bool {
	out := make(map[string]bool, len(Entries))
	for _, entry := range Entries {
		out[filepath.Clean(expand(entry.Path))] = true
	}
	return out
}
