// Package appdir 负责解析固定的目录布局。
//
// 两条不可配置的路径：
//   - ~/.xin/skills       技能本体（只读资产：本包只检查，不创建、不写入）
//   - ~/.xin-skill-vault  应用数据（config / db / cache / logs / trash / snapshots）
//
// 提示词根目录默认 ~/.xin/prompts，可在配置里改。
package appdir

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Paths 是应用运行期的目录事实。
type Paths struct {
	Home           string
	Skills         string // ~/.xin/skills
	DisabledSkills string // ~/.xin/skills/.disabled
	AppDir         string // ~/.xin-skill-vault
	ConfigFile     string // ~/.xin-skill-vault/config.json
	DBFile         string // ~/.xin-skill-vault/vault.db
	Prompts        string // 默认 ~/.xin/prompts
}

// Resolve 使用当前用户的家目录。
func Resolve() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve home: %w", err)
	}
	return At(home), nil
}

// At 用指定家目录解析，测试里可以指向临时目录。
func At(home string) Paths {
	xin := filepath.Join(home, ".xin")
	app := filepath.Join(home, ".xin-skill-vault")
	return Paths{
		Home:           home,
		Skills:         filepath.Join(xin, "skills"),
		DisabledSkills: filepath.Join(xin, "skills", ".disabled"),
		AppDir:         app,
		ConfigFile:     filepath.Join(app, "config.json"),
		DBFile:         filepath.Join(app, "vault.db"),
		Prompts:        filepath.Join(xin, "prompts"),
	}
}

// EnsureAppDirs 只创建应用数据目录，绝不创建或修改技能目录。
func (p Paths) EnsureAppDirs() error {
	for _, dir := range []string{
		p.AppDir,
		filepath.Join(p.AppDir, "cache"),
		filepath.Join(p.AppDir, "logs"),
		filepath.Join(p.AppDir, "trash"),
		filepath.Join(p.AppDir, "snapshots"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return nil
}

// SkillsExists 只读探测技能库是否存在。
func (p Paths) SkillsExists() bool {
	info, err := os.Stat(p.Skills)
	return err == nil && info.IsDir()
}

// SkillsReadOnly 是给 UI 的提示：v1 不会删除或改写已有技能。
func (p Paths) SkillsReadOnly() bool { return true }

var (
	winEnv  = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)
	unixEnv = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?`)
)

// ExpandPath 展开 ~、%VAR%、$VAR%；未知变量保留原样。
func (p Paths) ExpandPath(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return s
	}
	if s == "~" {
		return p.Home
	}
	if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
		s = filepath.Join(p.Home, s[2:])
	}
	s = winEnv.ReplaceAllStringFunc(s, func(m string) string {
		key := m[1 : len(m)-1]
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return m
	})
	s = unixEnv.ReplaceAllStringFunc(s, func(m string) string {
		key := strings.Trim(m, "${}")
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return m
	})
	return filepath.Clean(s)
}
