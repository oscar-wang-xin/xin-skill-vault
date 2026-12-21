package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ListPromptCategories 扫描 promptRoot，返回真实目录与每个分类的提示词数量。
func (s *Service) ListPromptCategories() ([]ipc.PromptCategoryDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root := s.promptRoot()
	out := []ipc.PromptCategoryDTO{}
	// 计数以磁盘上的文件为准：ListPrompts 会先扫文件、顺带刷新索引。
	prompts, err := s.ListPrompts()
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, p := range prompts {
		counts[p.Category]++
	}
	seen := map[string]bool{}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() || path == root {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(rel)
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			parent := ""
			if idx := strings.LastIndex(name, "/"); idx > 0 {
				parent = name[:idx]
			}
			seen[name] = true
			out = append(out, ipc.PromptCategoryDTO{Name: name, Path: path, Parent: parent, Count: counts[name]})
			return nil
		})
		if err != nil {
			return nil, ipc.Wrap(ipc.CodeIO, "扫描提示词分类失败", err)
		}
	}
	for name, count := range counts {
		if name == "" || seen[name] {
			continue
		}
		parent := ""
		if idx := strings.LastIndex(name, "/"); idx > 0 {
			parent = name[:idx]
		}
		out = append(out, ipc.PromptCategoryDTO{Name: name, Path: filepath.Join(root, filepath.FromSlash(name)), Parent: parent, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CreatePromptCategory 在 promptRoot 下创建分类目录。
func (s *Service) CreatePromptCategory(name string) ([]ipc.PromptCategoryDTO, error) {
	s.beginOp()
	defer s.endOp()
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "分类名称不能为空")
	}
	dir, err := promptCategoryDir(s.promptRoot(), name)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeInvalidArg, "分类名称不合法", err)
	}
	if _, err := os.Stat(dir); err == nil {
		return nil, ipc.NewError(ipc.CodeConflict, "分类已存在")
	} else if !os.IsNotExist(err) {
		return nil, ipc.Wrap(ipc.CodeIO, "检查分类失败", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, ipc.Wrap(ipc.CodeIO, "创建分类失败", err)
	}
	return s.ListPromptCategories()
}

// RenamePromptCategory 重命名分类，并同步数据库里的分类与文件路径。
func (s *Service) RenamePromptCategory(req ipc.PromptCategoryRequest) ([]ipc.PromptCategoryDTO, error) {
	s.beginOp()
	defer s.endOp()
	oldName := strings.TrimSpace(req.Name)
	newName := strings.TrimSpace(req.NewName)
	if oldName == "" || newName == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "分类名称不能为空")
	}
	oldDir, err := promptCategoryDir(s.promptRoot(), oldName)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeInvalidArg, "原分类名称不合法", err)
	}
	newDir, err := promptCategoryDir(s.promptRoot(), newName)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeInvalidArg, "新分类名称不合法", err)
	}
	if _, err := os.Stat(oldDir); err != nil {
		return nil, ipc.NewError(ipc.CodeNotFound, "分类不存在")
	}
	if _, err := os.Stat(newDir); err == nil {
		return nil, ipc.NewError(ipc.CodeConflict, "目标分类已存在")
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return nil, ipc.Wrap(ipc.CodeIO, "重命名分类目录失败", err)
	}
	// 文件是数据源，frontmatter 里的 category 也要跟着改，否则下次扫描会读回旧分类。
	if err := rewritePromptCategory(newDir, oldName, newName); err != nil {
		_ = os.Rename(newDir, oldDir)
		return nil, ipc.Wrap(ipc.CodeIO, "更新提示词文件分类失败", err)
	}
	tx, err := s.conn.Begin()
	if err != nil {
		_ = os.Rename(newDir, oldDir)
		return nil, ipc.Wrap(ipc.CodeDB, "开始分类事务失败", err)
	}
	defer tx.Rollback()
	// DB 写失败：把目录与 frontmatter 一起回滚回原名，别留「目录旧名、内容新名」的半截状态。
	rollbackDir := func() {
		_ = os.Rename(newDir, oldDir)
		_ = rewritePromptCategory(oldDir, newName, oldName)
	}
	if _, err := tx.Exec("UPDATE prompts SET category = ? WHERE category = ?", newName, oldName); err != nil {
		rollbackDir()
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词分类失败", err)
	}
	if _, err := tx.Exec("UPDATE prompt_versions SET category = ? WHERE category = ?", newName, oldName); err != nil {
		rollbackDir()
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词版本分类失败", err)
	}
	if _, err := tx.Exec("UPDATE prompts SET file_path = REPLACE(file_path, ?, ?) WHERE file_path LIKE ?", oldDir, newDir, oldDir+string(os.PathSeparator)+"%"); err != nil {
		rollbackDir()
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词文件路径失败", err)
	}
	if _, err := tx.Exec("UPDATE prompt_versions SET file_path = REPLACE(file_path, ?, ?) WHERE file_path LIKE ?", oldDir, newDir, oldDir+string(os.PathSeparator)+"%"); err != nil {
		rollbackDir()
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词版本路径失败", err)
	}
	if err := tx.Commit(); err != nil {
		rollbackDir()
		return nil, ipc.Wrap(ipc.CodeDB, "提交分类失败", err)
	}
	return s.ListPromptCategories()
}

// DeletePromptCategory 只允许删除空分类，避免误删提示词。
func (s *Service) DeletePromptCategory(name string) ([]ipc.PromptCategoryDTO, error) {
	s.beginOp()
	defer s.endOp()
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "分类名称不能为空")
	}
	dir, err := promptCategoryDir(s.promptRoot(), name)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeInvalidArg, "分类名称不合法", err)
	}
	// 空不空看磁盘（文件是唯一数据源），不看索引：手工放进 .md 还没同步索引时，
	// 按索引判空会把有内容的分类删掉。
	hasPrompt := false
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			hasPrompt = true
			return fs.SkipAll
		}
		return nil
	})
	if hasPrompt {
		return nil, ipc.NewError(ipc.CodeConflict, "分类里还有提示词，不能删除")
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, ipc.Wrap(ipc.CodeIO, "删除分类目录失败", err)
	}
	return s.ListPromptCategories()
}

// rewritePromptCategory 把目录下所有 .md 的 category 字段改成新名字。
//
// 只改 frontmatter 里那几行，正文原样保留——这里不该碰用户的内容。
func rewritePromptCategory(dir, oldName, newName string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !strings.HasPrefix(text, "---\n") {
			continue
		}
		end := strings.Index(text[4:], "\n---\n")
		if end < 0 {
			continue
		}
		meta := text[4 : 4+end]
		body := text[4+end+5:]

		lines := strings.Split(meta, "\n")
		replaced := false
		for i, line := range lines {
			if strings.HasPrefix(line, "category:") {
				lines[i] = "category: " + newName
				replaced = true
			}
		}
		if !replaced {
			continue
		}
		content := "---\n" + strings.Join(lines, "\n") + "\n---\n\n" + body
		if err := fsx.WriteFileAtomic(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	_ = oldName // 保留参数以便将来按旧名精确匹配
	return nil
}
