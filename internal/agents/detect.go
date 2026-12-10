package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 探测原则：一个 Agent 是否装在本机，不能只看它的技能目录存不存在。
//
// 技能目录可能被安装器顺手建出来（npx skills 会给每个知名 Agent 都建一个
// 空的 <dir>/skills），也可能因为用户还没分发过任何技能而根本不存在，
// 但 Agent 本身已经装了。反过来，只在技能目录被删掉之后才判定「没装」也不对。
//
// 所以判定改成多信号：技能目录、Agent 配置根、可执行文件，任一成立即视为已安装。
// 配置根必须带有 skills 以外的真实内容才算数，避免被空壳目录骗过。

// skillsDirNames 是各 Agent 存放技能的末级目录名。
var skillsDirNames = map[string]bool{"skills": true, "library": true}

// Root 返回技能目录对应的 Agent 配置根。
//
//   - ~/.claude/skills          → ~/.claude
//   - ~/.config/opencode/skills → ~/.config/opencode
//   - ~/.config/magpie/library  → ~/.config/magpie
//
// 末级不是 skills / library 时返回空串，调用方据此跳过根目录信号。
func Root(skillsPath string) string {
	clean := filepath.Clean(strings.TrimSpace(skillsPath))
	if clean == "" {
		return ""
	}
	if !skillsDirNames[strings.ToLower(filepath.Base(clean))] {
		return ""
	}
	root := filepath.Dir(clean)
	if root == clean {
		return ""
	}
	return root
}

// HasSubstance 报告目录是否带有「skills 以外」的真实内容。
//
// 只有 skills 与 .DS_Store 的目录视为空壳：那是安装器留下的，不是 Agent 自己建的。
// 目录无法读取时按无内容处理。
func HasSubstance(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if name == ".ds_store" {
			continue
		}
		if entry.IsDir() && skillsDirNames[name] {
			continue
		}
		return true
	}
	return false
}

// Installed 多信号判定 Agent 是否装在本机。
//
// expand 负责把 ~ 与环境变量展开成绝对路径；传 nil 时按原样使用。
func Installed(entry CatalogEntry, expand func(string) string) bool {
	if expand == nil {
		expand = func(value string) string { return value }
	}
	skillsPath := expand(entry.Path)

	// 信号一：技能目录本身存在。这是最强信号，哪怕里面还没放技能。
	if info, err := os.Stat(skillsPath); err == nil && info.IsDir() {
		return true
	}

	// 信号二：Agent 的配置根存在，且不是安装器留下的空壳。
	if root := Root(skillsPath); root != "" {
		if info, err := os.Stat(root); err == nil && info.IsDir() && HasSubstance(root) {
			return true
		}
	}

	// 信号三：命令行工具在 PATH 上。只对清单里写了命令名的条目生效。
	for _, bin := range entry.Bins {
		if bin == "" {
			continue
		}
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}
