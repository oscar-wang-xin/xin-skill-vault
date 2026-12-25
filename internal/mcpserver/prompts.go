package mcpserver

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/promptmd"
)

type promptEntry struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Version  int      `json:"version"`
	Pinned   bool     `json:"pinned"`
	Body     string   `json:"body,omitempty"`
	Snippet  string   `json:"snippet,omitempty"`
	FilePath string   `json:"filePath,omitempty"`
}

type promptIndex struct {
	root string
}

func newPromptIndex(root string) (*promptIndex, error) {
	if info, err := os.Lstat(root); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("prompts root is a symlink; refusing to follow")
	}
	return &promptIndex{root: filepath.Clean(root)}, nil
}

// enumerate 扫描 promptRoot 下所有 .md，按 id 归集版本，与 vault.scanPromptFiles 同规则。
func (idx *promptIndex) enumerate() (map[string][]promptmd.File, error) {
	out := map[string][]promptmd.File{}
	err := filepath.WalkDir(idx.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != idx.root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxFileBytes {
			return nil
		}
		item, err := promptmd.Parse(path)
		if err != nil || item.ID == "" {
			return nil
		}
		// 直接放在提示词根目录下的文件，目录名 "prompts" 不是分类。
		if !item.CategoryDeclared && filepath.Clean(filepath.Dir(path)) == idx.root {
			item.Category = promptmd.Uncategorized
		}
		out[item.ID] = append(out[item.ID], item)
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	for id := range out {
		sort.SliceStable(out[id], func(i, j int) bool {
			if out[id][i].Pinned != out[id][j].Pinned {
				return out[id][i].Pinned
			}
			return out[id][i].Version > out[id][j].Version
		})
	}
	return out, nil
}

// displayVersion 取「置顶版本，否则最高版本号」，与浮窗 / get_prompt 一致。
func displayVersion(versions []promptmd.File) promptmd.File {
	return versions[0]
}

func toPromptEntry(id string, versions []promptmd.File) promptEntry {
	cur := displayVersion(versions)
	return promptEntry{
		ID:       id,
		Title:    cur.Title,
		Category: cur.Category,
		Tags:     cur.Tags,
		Version:  cur.Version,
		Pinned:   cur.Pinned,
		Body:     cur.Body,
		FilePath: cur.FilePath,
	}
}

func (s *Server) toolListPrompts(args map[string]any) (any, error) {
	category, err := argString(args, "category")
	if err != nil {
		return nil, err
	}
	tag, err := argString(args, "tag")
	if err != nil {
		return nil, err
	}
	limit, err := argInt(args, "limit", 50, 200)
	if err != nil {
		return nil, err
	}
	offset, err := argInt(args, "offset", 0, 100000)
	if err != nil {
		return nil, err
	}
	all, err := s.prompts.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描提示词目录失败: %w", err)
	}
	items := make([]promptEntry, 0, len(all))
	for id, versions := range all {
		entry := toPromptEntry(id, versions)
		if category != "" && !strings.EqualFold(entry.Category, category) {
			continue
		}
		if tag != "" && !containsFold(entry.Tags, tag) {
			continue
		}
		entry.Body = ""
		entry.FilePath = ""
		items = append(items, entry)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Pinned != items[j].Pinned {
			return items[i].Pinned
		}
		return items[i].Title < items[j].Title
	})
	total := len(items)
	if offset >= total {
		return map[string]any{"total": total, "items": []promptEntry{}}, nil
	}
	page := items[offset:]
	if limit < len(page) {
		page = page[:limit]
	}
	return map[string]any{"total": total, "items": page}, nil
}

func (s *Server) toolSearchPrompts(args map[string]any) (any, error) {
	query, err := argString(args, "query")
	if err != nil {
		return nil, err
	}
	if query == "" {
		return nil, fmt.Errorf("E_INVALID_ARG: query 必填")
	}
	limit, err := argInt(args, "limit", 20, 100)
	if err != nil {
		return nil, err
	}
	all, err := s.prompts.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描提示词目录失败: %w", err)
	}
	type scored struct {
		entry promptEntry
		score int
	}
	hits := make([]scored, 0)
	for id, versions := range all {
		cur := displayVersion(versions)
		hay := strings.Join([]string{cur.Title, cur.Category, strings.Join(cur.Tags, " "), cur.Body}, "\n")
		score, snippet := scoreMatch(query, cur.Title+" "+cur.Category+" "+strings.Join(cur.Tags, " "), "", cur.Body)
		if score == 0 {
			// 标题/分类/标签命中但正文没命中时，scoreMatch 返回 0；这里兜底。
			lowerHay := strings.ToLower(hay)
			terms := strings.Fields(strings.ToLower(query))
			ok := true
			for _, t := range terms {
				if !strings.Contains(lowerHay, t) {
					ok = false
					break
				}
			}
			if ok {
				score = 3
				snippet = snippetAround(lowerHay, terms[0], 120)
			}
		}
		if score == 0 {
			continue
		}
		entry := toPromptEntry(id, versions)
		entry.Body = ""
		entry.FilePath = ""
		entry.Snippet = snippet
		hits = append(hits, scored{entry: entry, score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].entry.Title < hits[j].entry.Title
	})
	out := make([]promptEntry, 0, min(limit, len(hits)))
	for i, h := range hits {
		if i >= limit {
			break
		}
		out = append(out, h.entry)
	}
	return map[string]any{"total": len(hits), "items": out}, nil
}

func (s *Server) toolGetPrompt(args map[string]any) (any, error) {
	id, err := argString(args, "id")
	if err != nil {
		return nil, err
	}
	title, err := argString(args, "title")
	if err != nil {
		return nil, err
	}
	category, err := argString(args, "category")
	if err != nil {
		return nil, err
	}
	if id == "" && title == "" {
		return nil, fmt.Errorf("E_INVALID_ARG: 需要提供 id 或 title")
	}
	if id != "" {
		if err := rejectPathLike(id); err != nil {
			return nil, err
		}
	}
	all, err := s.prompts.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描提示词目录失败: %w", err)
	}
	if id != "" {
		versions, ok := all[id]
		if !ok {
			return nil, fmt.Errorf("E_NOT_FOUND: 提示词 %q 不存在", id)
		}
		return toPromptEntry(id, versions), nil
	}
	// 按标题找；多个同名时按分类消歧，否则报冲突让用户收窄。
	var matches []string
	for key, versions := range all {
		cur := displayVersion(versions)
		if !strings.EqualFold(cur.Title, title) {
			continue
		}
		if category != "" && !strings.EqualFold(cur.Category, category) {
			continue
		}
		matches = append(matches, key)
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return nil, fmt.Errorf("E_NOT_FOUND: 找不到标题为 %q 的提示词", title)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("E_AMBIGUOUS: 有 %d 条同名提示词，请用 id 或 category 消歧", len(matches))
	}
	return toPromptEntry(matches[0], all[matches[0]]), nil
}

// toolListAgents 只返回静态目录清单。
//
// 分发关系存在 vault.db，v1 不读 DB，因此不提供每个 Agent 的已分发数量，
// 也不扫描任何 Agent 的数据根——宁可少给字段，也不给一个恒为 0 的假数字。
func (s *Server) toolListAgents(_ map[string]any) (any, error) {
	dirs := agents.KnownProjectDirs()
	ids := make([]string, 0, len(dirs))
	for id := range dirs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"id": id, "name": id})
	}
	return map[string]any{"total": len(items), "items": items}, nil
}
