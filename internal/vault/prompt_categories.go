package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/ipc"
)

// ListPromptCategories 扫描 promptRoot，返回真实目录与每个分类的提示词数量。
func (s *Service) ListPromptCategories() ([]ipc.PromptCategoryDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root := s.promptRoot()
	out := []ipc.PromptCategoryDTO{}
	counts := map[string]int{}
	rows, err := s.conn.Query("SELECT COALESCE(category,'') FROM prompts")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取提示词分类失败", err)
	}
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			rows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析提示词分类失败", err)
		}
		counts[category]++
	}
	rows.Close()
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
	tx, err := s.conn.Begin()
	if err != nil {
		_ = os.Rename(newDir, oldDir)
		return nil, ipc.Wrap(ipc.CodeDB, "开始分类事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE prompts SET category = ? WHERE category = ?", newName, oldName); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词分类失败", err)
	}
	if _, err := tx.Exec("UPDATE prompt_versions SET category = ? WHERE category = ?", newName, oldName); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词版本分类失败", err)
	}
	if _, err := tx.Exec("UPDATE prompts SET file_path = REPLACE(file_path, ?, ?) WHERE file_path LIKE ?", oldDir, newDir, oldDir+string(os.PathSeparator)+"%"); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词文件路径失败", err)
	}
	if _, err := tx.Exec("UPDATE prompt_versions SET file_path = REPLACE(file_path, ?, ?) WHERE file_path LIKE ?", oldDir, newDir, oldDir+string(os.PathSeparator)+"%"); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "更新提示词版本路径失败", err)
	}
	if err := tx.Commit(); err != nil {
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
	var count int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompts WHERE category = ? OR category LIKE ?", name, name+"/%").Scan(&count); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "检查分类失败", err)
	}
	if count > 0 {
		return nil, ipc.NewError(ipc.CodeConflict, "分类里还有提示词，不能删除")
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, ipc.Wrap(ipc.CodeIO, "删除分类目录失败", err)
	}
	return s.ListPromptCategories()
}
