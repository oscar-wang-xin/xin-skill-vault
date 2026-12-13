package sessions

import (
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/fsx"
)

// roots 展开一个来源所有可能的会话目录。
//
// 顺序与工具自己的读取顺序一致：
//
//  1. 环境变量指到的目录（Claude 的 CLAUDE_CONFIG_DIR、Codex 的 CODEX_HOME）；
//  2. 规则里声明的默认目录；
//  3. 家目录下的同族目录——多账号就是每个账号一个配置目录
//     （~/.claude-work 与 ~/.claude 并存），没有地方记录它们，只能按
//     名字前缀找，并且必须带 Marker 子目录（projects / sessions）
//     才算数，否则 .claude.json、.codexhost 这类同名文件也会被当成会话位置。
func roots(src Source) []string {
	home, _ := os.UserHomeDir()
	return rootsIn(home, src)
}

// rootsIn 是 roots，home 由调用方给出，便于测试。
func rootsIn(home string, src Source) []string {
	out := make([]string, 0, 4)
	seen := make(map[string]bool, 4)
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if p == "." {
			return
		}
		// Windows 路径大小写不敏感，去重时统一小写。
		key := strings.ToLower(p)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}

	// 1. 环境变量优先。
	if src.EnvVar != "" {
		if v := strings.TrimSpace(os.Getenv(src.EnvVar)); v != "" && filepath.IsAbs(v) {
			if src.EnvSub != "" {
				v = filepath.Join(v, src.EnvSub)
			}
			add(v)
		}
	}

	// 2. 默认目录。
	if src.Root != "" {
		if p, err := fsx.ExpandHome(src.Root); err == nil {
			add(p)
		}
	}

	// 3. 家目录下的同族目录，带 Marker 才算。
	if src.SiblingPrefix != "" && src.Marker != "" && home != "" {
		entries, err := os.ReadDir(home)
		if err == nil {
			for _, e := range entries {
				// IsDir 不跟随符号链接：~/.claude 被做成 junction 或
				// symlink 时它是 false，会漏掉整个账号。用 Stat 再判一次。
				if !e.IsDir() {
					fi, err := os.Stat(filepath.Join(home, e.Name()))
					if err != nil || !fi.IsDir() {
						continue
					}
				}
				if !strings.HasPrefix(strings.ToLower(e.Name()), src.SiblingPrefix) {
					continue
				}
				dir := filepath.Join(home, e.Name())
				if hasMarker(dir, src.Marker) {
					add(filepath.Join(dir, src.Marker))
				}
				// 再下一层：~/.claude-profiles/work。
				subs, err := os.ReadDir(dir)
				if err != nil {
					continue
				}
				for _, s := range subs {
					if !s.IsDir() {
						continue
					}
					nested := filepath.Join(dir, s.Name())
					if hasMarker(nested, src.Marker) {
						add(filepath.Join(nested, src.Marker))
					}
				}
			}
		}
	}
	return out
}

func hasMarker(dir, marker string) bool {
	fi, err := os.Stat(filepath.Join(dir, marker))
	return err == nil && fi.IsDir()
}
