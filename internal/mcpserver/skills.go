package mcpserver

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/fsx"
)

const (
	// maxFileBytes 是单文件读取上限；SKILL.md 超这个数视为异常，不截断。
	maxFileBytes = 1 << 20
	// maxResponseBytes 是单次工具返回上限，超出在结构层裁剪并标 truncated（不硬切 JSON 字节）。
	maxResponseBytes = 200 << 10
)

// skillEntry 是从磁盘枚举出来的一个技能。
type skillEntry struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Tags        []string `json:"tags"`
	Enabled     bool     `json:"enabled"`
	Path        string   `json:"path"`
	Content     string   `json:"content,omitempty"`
	Snippet     string   `json:"snippet,omitempty"`
	Link        bool     `json:"link,omitempty"`
}

type skillIndex struct {
	root     string // 非便携 ~/.xin/skills，便携 <data>/skills
	disabled string
}

func newSkillIndex(root, disabled string) (*skillIndex, error) {
	idx := &skillIndex{
		root:     filepath.Clean(root),
		disabled: filepath.Clean(disabled),
	}
	if info, err := os.Lstat(idx.root); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("skills root is a symlink; refusing to follow")
	}
	return idx, nil
}

// enumerate 只枚举根目录下的直接子目录，绝不接受来自调用方的路径片段。
func (idx *skillIndex) enumerate() ([]skillEntry, error) {
	return idx.enumerateWithDisabled(false)
}

// enumerateWithDisabled 在 includeDisabled 为真时，把 .disabled/ 下的技能也读出，
// 与主程序「技能库」对停用技能的可见性保持一致。
func (idx *skillIndex) enumerateWithDisabled(includeDisabled bool) ([]skillEntry, error) {
	disabled := map[string]bool{}
	if entries, err := os.ReadDir(idx.disabled); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				disabled[e.Name()] = true
			}
		}
	}
	type dirItem struct {
		slug     string
		full     string
		disabled bool
	}
	var dirs []dirItem
	collect := func(root string, isDisabled bool) error {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		for _, d := range entries {
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(root, name)
			info, err := os.Lstat(full) // 不跟随符号链接 / junction
			if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			dirs = append(dirs, dirItem{slug: name, full: full, disabled: isDisabled})
		}
		return nil
	}
	if err := collect(idx.root, false); err != nil {
		return nil, err
	}
	if includeDisabled {
		if err := collect(idx.disabled, true); err != nil {
			return nil, err
		}
	}

	out := make([]skillEntry, 0, len(dirs))
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(d.full, "SKILL.md"))
		if err != nil || len(raw) > maxFileBytes {
			continue
		}
		meta, err := fsx.ParseFrontmatter(raw)
		if err != nil {
			// 单条技能解析失败不应让整个 MCP 挂掉；跳过即可。
			continue
		}
		item := skillEntry{
			Slug:        d.slug,
			Name:        meta.Name,
			Description: meta.Description,
			Version:     meta.Version,
			Tags:        meta.Tags,
			Enabled:     !d.disabled && !disabled[d.slug],
			Path:        d.full,
		}
		if item.Name == "" {
			item.Name = d.slug
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

// find 用「枚举再匹配」找技能：入参只作匹配键，永远不拼进路径。
func (idx *skillIndex) find(slug string) (skillEntry, error) {
	if err := rejectPathLike(slug); err != nil {
		return skillEntry{}, err
	}
	all, err := idx.enumerate()
	if err != nil {
		return skillEntry{}, err
	}
	for _, item := range all {
		if item.Slug == slug {
			return item, nil
		}
	}
	return skillEntry{}, fmt.Errorf("E_NOT_FOUND: 技能 %q 不在技能库中", slug)
}

// rejectPathLike 拦掉任何看起来像路径或绝对路径的入参。
// 即使我们从不拼路径，早拦也能给出更清楚的错误，避免后续被当作搜索词。
func rejectPathLike(s string) error {
	if s == "" {
		return fmt.Errorf("E_INVALID_ARG: 参数不能为空")
	}
	if strings.Contains(s, "..") || strings.ContainsAny(s, `\/:*?"<>|`) {
		return fmt.Errorf("E_INVALID_ARG: 参数含非法路径字符")
	}
	if strings.HasPrefix(s, ".") {
		return fmt.Errorf("E_INVALID_ARG: 参数不能以点开头")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("E_INVALID_ARG: 参数含控制字符")
		}
	}
	return nil
}

func (s *Server) toolListSkills(args map[string]any) (any, error) {
	status, err := argString(args, "status")
	if err != nil {
		return nil, err
	}
	if status == "" {
		status = "enabled"
	}
	if status != "enabled" && status != "disabled" && status != "all" {
		return nil, fmt.Errorf("E_INVALID_ARG: status 只能是 enabled / disabled / all")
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
	all, err := s.skills.enumerateWithDisabled(status != "enabled")
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描技能库失败: %w", err)
	}
	filtered := make([]skillEntry, 0, len(all))
	for _, item := range all {
		if status == "enabled" && !item.Enabled {
			continue
		}
		if status == "disabled" && item.Enabled {
			continue
		}
		if tag != "" && !containsFold(item.Tags, tag) {
			continue
		}
		item.Path = s.maskPath(item.Path)
		filtered = append(filtered, item)
	}
	total := len(filtered)
	if offset >= total {
		return map[string]any{"total": total, "items": []skillEntry{}}, nil
	}
	page := filtered[offset:]
	if limit < len(page) {
		page = page[:limit]
	}
	return map[string]any{"total": total, "items": page}, nil
}

func (s *Server) toolSearchSkills(args map[string]any) (any, error) {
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
	all, err := s.skills.enumerate()
	if err != nil {
		return nil, fmt.Errorf("E_IO: 扫描技能库失败: %w", err)
	}
	type scored struct {
		item  skillEntry
		score int
	}
	hits := make([]scored, 0)
	for _, item := range all {
		if !item.Enabled {
			continue
		}
		content, readErr := readSkillContent(item.Path)
		if readErr != nil {
			continue
		}
		score, snippet := scoreMatch(query, item.Name, item.Description, content)
		if score == 0 {
			continue
		}
		item.Content = ""
		item.Path = s.maskPath(item.Path)
		item.Snippet = snippet
		hits = append(hits, scored{item: item, score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].item.Slug < hits[j].item.Slug
	})
	out := make([]skillEntry, 0, min(limit, len(hits)))
	for i, h := range hits {
		if i >= limit {
			break
		}
		out = append(out, h.item)
	}
	return map[string]any{"total": len(hits), "items": out}, nil
}

func (s *Server) toolGetSkill(args map[string]any) (any, error) {
	slug, err := argString(args, "slug")
	if err != nil {
		return nil, err
	}
	item, err := s.skills.find(slug)
	if err != nil {
		return nil, err
	}
	content, err := readSkillContent(item.Path)
	if err != nil {
		return nil, fmt.Errorf("E_IO: 读取 SKILL.md 失败: %w", err)
	}
	files, err := listSkillFiles(item.Path)
	if err != nil {
		return nil, fmt.Errorf("E_IO: 列举技能文件失败: %w", err)
	}
	item.Content = content
	item.Path = s.maskPath(item.Path)
	return map[string]any{
		"slug":        item.Slug,
		"name":        item.Name,
		"description": item.Description,
		"version":     item.Version,
		"tags":        item.Tags,
		"enabled":     item.Enabled,
		"path":        item.Path,
		"files":       files,
		"content":     item.Content,
	}, nil
}

func readSkillContent(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return "", err
	}
	if len(raw) > maxFileBytes {
		return "", fmt.Errorf("SKILL.md 超过 1MB 上限")
	}
	return string(raw), nil
}

// listSkillFiles 只列相对路径与大小，不跟随符号链接、不返回目录外目标。
func listSkillFiles(dir string) ([]map[string]any, error) {
	out := []map[string]any{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == dir {
			return nil
		}
		// 不跟随链接目录；链接文件只标 link，不读目标。
		if d.Type()&os.ModeSymlink != 0 {
			rel, relErr := filepath.Rel(dir, path)
			if relErr == nil {
				out = append(out, map[string]any{"path": filepath.ToSlash(rel), "link": true})
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return nil
		}
		out = append(out, map[string]any{
			"path": filepath.ToSlash(rel),
			"size": info.Size(),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		return out[i]["path"].(string) < out[j]["path"].(string)
	})
	return out, err
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

// scoreMatch 做「子串 + 分词 + 权重」打分，并生成一个命中片段。
// name 命中权重最高，description 次之，正文最低。
func scoreMatch(query, name, description, body string) (int, string) {
	q := strings.ToLower(strings.TrimSpace(query))
	terms := strings.Fields(q)
	if len(terms) == 0 {
		return 0, ""
	}
	lowerName := strings.ToLower(name)
	lowerDesc := strings.ToLower(description)
	lowerBody := strings.ToLower(body)
	score := 0
	for _, term := range terms {
		if strings.Contains(lowerName, term) {
			score += 10
		}
		if strings.Contains(lowerDesc, term) {
			score += 5
		}
		if strings.Contains(lowerBody, term) {
			score += 1
		}
	}
	// 全部词至少命中一处才算命中，避免「或」式宽泛结果。
	for _, term := range terms {
		if !strings.Contains(lowerName, term) && !strings.Contains(lowerDesc, term) && !strings.Contains(lowerBody, term) {
			return 0, ""
		}
	}
	return score, snippetAround(lowerBody, terms[0], 120)
}

func snippetAround(text, term string, radius int) string {
	idx := strings.Index(text, term)
	if idx < 0 {
		if len(text) <= radius*2 {
			return text
		}
		return text[:radius*2] + "…"
	}
	start := idx - radius
	if start < 0 {
		start = 0
	}
	end := idx + len(term) + radius
	if end > len(text) {
		end = len(text)
	}
	snippet := text[start:end]
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(text) {
		snippet += "…"
	}
	return snippet
}
