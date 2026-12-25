package mcpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"xinskillvault/internal/promptmd"
)

// 写开关：默认关闭。为 false 时两个写工具既不出现在 tools/list，
// 被调用也直接拒绝（不靠客户端自觉）。
//
// 来源只允许两处：
//  1. Options.AllowWrite（由调用方 / 测试显式传入）
//  2. resolvePaths 解析出的 ConfigFile（XIN_HOME 优先；非便携 <Home>/.xin-skill-vault/config.json，
//     便携 <data>/config.json）里的 mcpAllowWrite 单个布尔字段
//
// 刻意不 import internal/config，也不解析整份 config.json：
// 那份文件里有私有 feed 地址与本机路径，MCP 进程只读这一个键、不外泄其它内容。
func (s *Server) allowWrite() bool {
	if s.opts.AllowWrite != nil {
		return *s.opts.AllowWrite
	}
	return readMcpAllowWrite(s.opts.Home)
}

func readMcpAllowWrite(home string) bool {
	paths, err := resolvePaths(home)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(paths.ConfigFile)
	if err != nil || len(raw) > maxFileBytes {
		return false
	}
	var only struct {
		MCPAllowWrite bool `json:"mcpAllowWrite"`
	}
	if json.Unmarshal(raw, &only) != nil {
		return false
	}
	return only.MCPAllowWrite
}

// writeTools 返回当前开启的写工具定义；关闭时返回空切片。
func (s *Server) writeTools() []toolDef {
	if !s.allowWrite() {
		return nil
	}
	return []toolDef{
		{
			Name:        "save_prompt",
			Description: "新建一条提示词（写入提示词库）。标题与正文必填，category / tags 可选。同标题同分类同内容视为幂等，直接返回已有 ID；同标题不同内容默认拒绝，force=true 才另建一条。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":    map[string]any{"type": "string", "description": "提示词标题"},
					"body":     map[string]any{"type": "string", "description": "提示词正文"},
					"category": map[string]any{"type": "string", "description": "分类，默认未分类"},
					"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "标签列表"},
					"force":    map[string]any{"type": "boolean", "description": "同标题不同内容时是否仍另建一条"},
				},
				"required": []string{"title", "body"},
			},
		},
		{
			Name:        "update_prompt_meta",
			Description: "修改一条提示词的分类或标签（只改当前展示版本的 frontmatter）。标签只按 addTags / removeTags 增删，不整表覆盖；分类变更会移动文件。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":         map[string]any{"type": "string", "description": "提示词 ID"},
					"category":   map[string]any{"type": "string", "description": "新分类，留空表示不变"},
					"addTags":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"removeTags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"id"},
			},
		},
	}
}

func (s *Server) callWriteTool(name string, args map[string]any) (any, error) {
	if !s.allowWrite() {
		return nil, fmt.Errorf("E_WRITE_DISABLED: MCP 写工具已关闭，请在应用「设置 → 通用 → MCP server」或 config.json 里打开 mcpAllowWrite")
	}
	switch name {
	case "save_prompt":
		return s.toolSavePrompt(args)
	case "update_prompt_meta":
		return s.toolUpdatePromptMeta(args)
	default:
		return nil, fmt.Errorf("E_UNKNOWN_TOOL: 未知工具 %q", name)
	}
}

func (s *Server) toolSavePrompt(args map[string]any) (any, error) {
	title, err := argString(args, "title")
	if err != nil {
		return nil, err
	}
	body, err := argString(args, "body")
	if err != nil {
		return nil, err
	}
	category, err := argString(args, "category")
	if err != nil {
		return nil, err
	}
	if title == "" || strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("E_INVALID_ARG: title 与 body 不能为空")
	}
	category, err = promptmd.ValidateCategory(category)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	tags, err := argStringSlice(args, "tags")
	if err != nil {
		return nil, err
	}
	tags, err = promptmd.ValidateTags(tags)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	force, err := argBool(args, "force")
	if err != nil {
		return nil, err
	}

	all, err := s.prompts.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描提示词目录失败: %w", err)
	}
	// 判重：内容完全一致 → 幂等返回已有 ID。
	for id, versions := range all {
		cur := displayVersion(versions)
		if cur.Title == title && cur.Category == category && cur.Body == body {
			return map[string]any{"id": id, "skipped": true, "reason": "内容已存在"}, nil
		}
	}
	// 同标题同分类但内容不同 → 默认报冲突，除非 force=true。
	if !force {
		for id, versions := range all {
			cur := displayVersion(versions)
			if cur.Title == title && cur.Category == category {
				return map[string]any{"id": id, "conflict": true,
					"error": fmt.Sprintf("E_CONFLICT: 已存在同名提示词 %s，内容不同；force=true 可另建一条", id)}, nil
			}
		}
	}

	id := promptmd.NewID()
	now := time.Now().UTC().Format(time.RFC3339)
	content, err := promptmd.Marshal(id, 1, title, category, tags, body, now, now, false)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	path, err := promptmd.FilePath(s.prompts.root, category, id, 1)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	if err := promptmd.WriteAtomic(path, content, ""); err != nil {
		if errors.Is(err, promptmd.ErrConflict) {
			return nil, err
		}
		return nil, fmt.Errorf("E_IO: 写入提示词失败: %w", err)
	}
	return map[string]any{"id": id, "version": 1, "category": category, "tags": tags, "skipped": false}, nil
}

// toolUpdatePromptMeta 修改当前展示版本的分类与标签。
//
// 只改 frontmatter，不动正文；分类变更是「写新路径 + 删旧路径」，
// 两步之间若新路径已存在则拒绝，不覆盖别人的文件。
func (s *Server) toolUpdatePromptMeta(args map[string]any) (any, error) {
	id, err := argString(args, "id")
	if err != nil {
		return nil, err
	}
	if err := rejectPathLike(id); err != nil {
		return nil, err
	}
	newCategory, err := argString(args, "category")
	if err != nil {
		return nil, err
	}
	if newCategory != "" {
		newCategory, err = promptmd.ValidateCategory(newCategory)
		if err != nil {
			return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
		}
	}
	addTags, err := argStringSlice(args, "addTags")
	if err != nil {
		return nil, err
	}
	removeTags, err := argStringSlice(args, "removeTags")
	if err != nil {
		return nil, err
	}

	all, err := s.prompts.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描提示词目录失败: %w", err)
	}
	versions, ok := all[id]
	if !ok {
		return nil, fmt.Errorf("E_NOT_FOUND: 提示词 %q 不存在", id)
	}
	cur := displayVersion(versions)
	// 读原始字节，算出内容哈希，供写前后比对。
	oldRaw, err := os.ReadFile(cur.FilePath)
	if err != nil {
		return nil, fmt.Errorf("E_IO: 读取提示词失败: %w", err)
	}
	oldHash := promptmd.HashBytes(oldRaw)

	category := cur.Category
	if newCategory != "" {
		category = newCategory
	}
	tags := applyTagChanges(cur.Tags, addTags, removeTags)
	tags, err = promptmd.ValidateTags(tags)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	content, err := promptmd.Marshal(cur.ID, cur.Version, cur.Title, category, tags, cur.Body,
		cur.CreatedAt, now, cur.Pinned)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}

	dst, err := promptmd.FilePath(s.prompts.root, category, cur.ID, cur.Version)
	if err != nil {
		return nil, fmt.Errorf("E_INVALID_ARG: %w", err)
	}
	if dst != cur.FilePath {
		// 分类变更：新路径必须不存在，写完后再删旧路径。
		if _, statErr := os.Lstat(dst); statErr == nil {
			return nil, fmt.Errorf("E_CONFLICT: 目标分类下已存在同名版本文件，未覆盖")
		}
		if err := promptmd.WriteAtomic(dst, content, ""); err != nil {
			return nil, fmt.Errorf("E_IO: 写入新分类失败: %w", err)
		}
		if err := os.Remove(cur.FilePath); err != nil {
			// 新文件已写成功但旧文件没删掉：优先保留内容，报给用户手动确认。
			return nil, fmt.Errorf("E_IO: 新分类已写入，但旧文件删除失败，请手动核对: %w", err)
		}
	} else {
		if err := promptmd.WriteAtomic(dst, content, oldHash); err != nil {
			if errors.Is(err, promptmd.ErrConflict) {
				return nil, err
			}
			return nil, fmt.Errorf("E_IO: 写入提示词失败: %w", err)
		}
	}
	return map[string]any{"id": cur.ID, "title": cur.Title, "category": category, "tags": tags}, nil
}

func applyTagChanges(cur, add, remove []string) []string {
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

func argStringSlice(args map[string]any, key string) ([]string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return nil, nil
	}
	raw, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("E_INVALID_ARG: %s 必须是字符串数组", key)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		str, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("E_INVALID_ARG: %s 里的元素必须是字符串", key)
		}
		out = append(out, str)
	}
	return out, nil
}

func argBool(args map[string]any, key string) (bool, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("E_INVALID_ARG: %s 必须是布尔值", key)
	}
	return b, nil
}
