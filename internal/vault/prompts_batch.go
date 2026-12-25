package vault

import (
	"fmt"
	"os"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/promptmd"
)

// BatchUpdatePrompts 批量修改多条提示词的分类和 / 或标签。
// 每条只改「当前展示版本」（置顶优先，否则最高版本号）的 frontmatter，正文不动；
// 分类变更会移动文件，标签按 AddTags / RemoveTags 增删而不是整表覆盖。
// 单条失败不影响其它条目，失败的 ID 与原因在 Failed 里如实返回。
// 与 MCP 的 update_prompt_meta 共用 internal/promptmd 的校验与原子写规则，
// 避免两处写盘行为走偏。
func (s *Service) BatchUpdatePrompts(req ipc.BatchUpdatePromptsRequest) (ipc.BatchUpdatePromptsResult, error) {
	s.beginOp()
	defer s.endOp()
	out := ipc.BatchUpdatePromptsResult{Failed: map[string]string{}}
	if len(req.IDs) == 0 {
		return out, ipc.NewError(ipc.CodeInvalidArg, "请先选择要修改的提示词")
	}
	// 先把所有入参校验完，避免改到一半才发现分类名非法。
	newCategory := ""
	if strings.TrimSpace(req.Category) != "" {
		var err error
		newCategory, err = promptmd.ValidateCategory(req.Category)
		if err != nil {
			return out, ipc.Wrap(ipc.CodeInvalidArg, "分类不合法", err)
		}
	}
	addTags, err := promptmd.ValidateTags(req.AddTags)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeInvalidArg, "新增标签不合法", err)
	}
	removeTags, err := promptmd.ValidateTags(req.RemoveTags)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeInvalidArg, "移除标签不合法", err)
	}
	if newCategory == "" && len(addTags) == 0 && len(removeTags) == 0 {
		return out, ipc.NewError(ipc.CodeInvalidArg, "没有需要修改的内容")
	}

	all, err := s.scanPromptFiles()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	root := s.promptRoot()

	seen := map[string]bool{}
	for _, id := range req.IDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		versions, ok := all[id]
		if !ok || len(versions) == 0 {
			out.Failed[id] = "提示词不存在"
			continue
		}
		cur := versions[0] // scanPromptFiles 已按「置顶优先 + 版本倒序」排好
		if err := s.batchUpdateOne(root, cur, newCategory, addTags, removeTags); err != nil {
			out.Failed[id] = err.Error()
			continue
		}
		out.Updated++
	}
	if _, err := s.ListPrompts(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "刷新提示词索引失败", err)
	}
	return out, nil
}

func (s *Service) batchUpdateOne(root string, cur promptFile, newCategory string, addTags, removeTags []string) error {
	oldRaw, err := os.ReadFile(cur.FilePath)
	if err != nil {
		return fmt.Errorf("读取失败: %w", err)
	}
	oldHash := promptmd.HashBytes(oldRaw)
	category := cur.Category
	if newCategory != "" {
		category = newCategory
	}
	tags := mergeTags(cur.Tags, addTags, removeTags)
	tags, err = promptmd.ValidateTags(tags)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	content, err := promptmd.Marshal(cur.ID, cur.Version, cur.Title, category, tags, cur.Body,
		cur.CreatedAt, now, cur.Pinned)
	if err != nil {
		return err
	}
	dst, err := promptmd.FilePath(root, category, cur.ID, cur.Version)
	if err != nil {
		return err
	}
	if dst != cur.FilePath {
		if _, statErr := os.Lstat(dst); statErr == nil {
			return fmt.Errorf("目标分类下已存在同名版本，未覆盖")
		}
		if err := promptmd.WriteAtomic(dst, content, ""); err != nil {
			return fmt.Errorf("写入新分类失败: %w", err)
		}
		if err := os.Remove(cur.FilePath); err != nil {
			return fmt.Errorf("新分类已写入，但旧文件删除失败，请手动核对: %w", err)
		}
		return nil
	}
	if err := promptmd.WriteAtomic(dst, content, oldHash); err != nil {
		return fmt.Errorf("写入失败: %w", err)
	}
	return nil
}

// mergeTags 按「只增删指定标签」合并，不整表覆盖。
func mergeTags(cur, add, remove []string) []string {
	rem := map[string]bool{}
	for _, t := range remove {
		rem[strings.TrimSpace(t)] = true
	}
	out := make([]string, 0, len(cur)+len(add))
	seen := map[string]bool{}
	for _, t := range cur {
		if rem[t] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	for _, raw := range add {
		t := strings.TrimSpace(raw)
		if t == "" || rem[t] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}
