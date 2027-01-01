package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
)

// safeAgentRoot 解析并校验 Agent 技能根目录。
// Agent 目录允许位于用户主目录下，也允许用户自定义到其他数据盘；但不能是
// 系统目录、主目录/应用数据/技能库的祖先或子目录，否则删除和移动操作可能
// 越过技能目录边界。
func (s *Service) safeAgentRoot(raw string) (string, error) {
	root := s.paths.ExpandPath(strings.TrimSpace(raw))
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("Agent 目录必须是绝对路径")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("无法解析 Agent 目录：%w", err)
	}
	root = normalizePath(resolved)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("Agent 技能目录不存在")
	}
	if isFilesystemRoot(root) || isSystemPath(root) {
		return "", fmt.Errorf("不能把系统目录作为 Agent 技能目录")
	}
	if samePath(root, s.paths.Home) ||
		within(root, s.paths.Home) ||
		within(root, s.paths.Skills) ||
		within(root, s.paths.AppDir) ||
		within(s.paths.Skills, root) ||
		within(s.paths.AppDir, root) {
		return "", fmt.Errorf("Agent 技能目录不能与主目录、技能库或应用数据重叠")
	}
	return root, nil
}

// safePromptRoot 解析提示词目录。restore 时只接受默认提示词目录及其子目录，
// 避免不可信备份把任意用户目录当作提示词目录清空；保存设置时允许其他数据盘，
// 但仍拒绝系统目录和保护目录。
func safePromptRoot(paths appdir.Paths, raw string, restore bool) (string, error) {
	root := paths.ExpandPath(strings.TrimSpace(raw))
	if root == "" {
		root = paths.Prompts
	}
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("提示词目录必须是绝对路径")
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = normalizePath(resolved)
	}
	if isFilesystemRoot(root) || isSystemPath(root) {
		return "", fmt.Errorf("提示词目录不能是系统目录")
	}
	// 默认目录由 appdir 决定：普通模式是 ~/.xin/prompts，便携模式是 <程序目录>/data/prompts，
	// 后者本来就在应用数据目录内。这里直接放行——否则便携版每次保存设置都会被自己的
	// 「目录不能重叠」校验拒掉。
	if samePath(root, paths.Prompts) {
		return root, nil
	}
	if samePath(root, paths.Home) ||
		within(root, paths.Home) ||
		within(root, paths.Skills) ||
		within(root, paths.AppDir) ||
		within(paths.Skills, root) ||
		within(paths.AppDir, root) {
		return "", fmt.Errorf("提示词目录不能与主目录、技能库或应用数据重叠")
	}
	if restore && !samePath(root, paths.Prompts) && !within(paths.Prompts, root) {
		return "", fmt.Errorf("备份中的提示词目录必须是默认提示词目录或其子目录")
	}
	return root, nil
}

func normalizePath(value string) string {
	value = strings.TrimSpace(value)
	if runtime.GOOS == "windows" {
		value = strings.TrimPrefix(value, `\?\`)
		value = strings.TrimPrefix(value, `\??\`)
	}
	return filepath.Clean(value)
}

func isFilesystemRoot(path string) bool {
	path = normalizePath(path)
	return filepath.Dir(path) == path
}

// canonicalPath 用于「是不是同一个位置」的比较：normalizePath 之后再展开 Windows 8.3 短名
// （CI runner 的 %TEMP% 是 C:\Users\RUNNER~1 这种短名，与长名 runneradmin 是同一个目录）。
// 不解析符号链接 / junction——链接本身的路径仍按链接路径比较。
func canonicalPath(value string) string { return fsx.CanonicalPath(value) }

func samePath(a, b string) bool {
	a, b = canonicalPath(a), canonicalPath(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isSystemPath(path string) bool {
	path = normalizePath(path)
	if runtime.GOOS != "windows" {
		for _, system := range []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/opt", "/boot", "/dev", "/proc", "/sys", "/root", "/var"} {
			if samePath(path, system) || within(system, path) || within(path, system) {
				return true
			}
		}
		return false
	}
	for _, env := range []string{"SystemRoot", "WINDIR", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		value := strings.TrimSpace(os.Getenv(env))
		if value == "" {
			continue
		}
		if samePath(path, value) || within(value, path) || within(path, value) {
			return true
		}
	}
	return false
}
