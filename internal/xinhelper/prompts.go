package xinhelper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
)

// Prompt 是浮窗列表里的一条提示词（只读视图）。
type Prompt struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Pinned   bool     `json:"pinned"`
	// PinnedAt 是置顶时间（与主程序共用 vault.db 的 prompt_pins），空 = 没置顶。
	PinnedAt string `json:"pinnedAt,omitempty"`
	Version  int    `json:"version"`
	// VersionPinned 是文件 frontmatter 里的 pinned：提示词管理里设为「默认展示」的那个版本。
	// 和 Pinned（卡片置顶，来自 vault.db 的 prompt_pins）是两件事，别混。
	VersionPinned bool   `json:"versionPinned,omitempty"`
	Body          string `json:"body"`
}

type promptMeta struct {
	ID       string   `yaml:"id"`
	Title    string   `yaml:"title"`
	Category string   `yaml:"category"`
	Tags     []string `yaml:"tags"`
	Version  int      `yaml:"version"`
	Pinned   bool     `yaml:"pinned"`
}

var versionSuffix = regexp.MustCompile(`-v(\d+)$`)

// LoadPrompts 扫描 root 下所有 *.md：同一个 id 优先取「版本置顶」的那份（frontmatter
// pinned: true，提示词管理里设为默认展示的版本），没有置顶版本时取版本号最高的。
// 卡片置顶优先（来自 pins）照旧影响排序。
//
// 目录结构：<root>/<分类>/<id>-v<N>.md。读不到 root 时返回空列表（不报错）。
// pins 是卡片置顶表（prompt_id → 置顶时间，见 LoadPromptPins），为空则没有置顶。
func LoadPrompts(root string, pins map[string]string) ([]Prompt, error) {
	best := map[string]Prompt{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // 单个文件/目录读不了就跳过，不打断整个列表
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		p, ok := parsePromptFile(path)
		if !ok {
			return nil
		}
		if cur, exists := best[p.ID]; !exists || preferPromptVersion(p, cur) {
			best[p.ID] = p
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]Prompt, 0, len(best))
	for id, p := range best {
		p.Pinned = pins[id] != ""
		p.PinnedAt = pins[id]
		out = append(out, p)
	}
	// 置顶的排最前；多条置顶按置顶时间倒序（最后置顶的在最上面）；其余按标题。
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if out[i].Pinned && out[i].PinnedAt != out[j].PinnedAt {
			return out[i].PinnedAt > out[j].PinnedAt
		}
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// preferPromptVersion 报告 a 是否该替换 b，成为这条提示词的展示版本：
// 版本置顶的优先；都置顶（或都没置顶）时取版本号大的。
func preferPromptVersion(a, b Prompt) bool {
	if a.VersionPinned != b.VersionPinned {
		return a.VersionPinned
	}
	return a.Version > b.Version
}

// parsePromptFile 解析一份提示词 md（frontmatter + 正文）。解析失败返回 false。
func parsePromptFile(path string) (Prompt, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Prompt{}, false
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	body := text
	meta := promptMeta{}
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---\n"); end >= 0 {
			if err := yaml.Unmarshal([]byte(text[4:4+end]), &meta); err != nil {
				return Prompt{}, false
			}
			body = text[4+end+5:]
		}
	}

	id := strings.TrimSpace(meta.ID)
	version := meta.Version
	if id == "" || version == 0 {
		fileID, fileVersion := idAndVersionFromName(path)
		if id == "" {
			id = fileID
		}
		if version == 0 {
			version = fileVersion
		}
	}
	if id == "" {
		return Prompt{}, false
	}

	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = id
	}
	category := strings.TrimSpace(meta.Category)
	if category == "" {
		category = filepath.Base(filepath.Dir(path)) // 分类目录名兜底
	}
	tags := meta.Tags
	if tags == nil {
		tags = []string{}
	}
	return Prompt{
		ID:            id,
		Title:         title,
		Category:      category,
		Tags:          tags,
		Pinned:        meta.Pinned,
		Version:       version,
		VersionPinned: meta.Pinned,
		Body:          strings.TrimSpace(body),
	}, true
}

// SavePromptInput 是「收纳卡」提交的内容。
type SavePromptInput struct {
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Body     string   `json:"body"`
}

var saveSeq atomic.Uint64

// SavePrompt 在 root/<分类>/ 下写一条新的提示词（v1）。
//
// 文件格式与主程序 CreatePrompt 写的 <id>-v1.md 一致；主程序每次 ListPrompts 都会重扫磁盘，
// 所以不需要通知它。
func SavePrompt(root string, in SavePromptInput) (Prompt, error) {
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	if title == "" || body == "" {
		return Prompt{}, errors.New("xinhelper: 标题和正文都不能为空")
	}
	category := strings.TrimSpace(in.Category)
	if category == "" {
		category = "未分类"
	}
	dir, err := categoryDir(root, category)
	if err != nil {
		return Prompt{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Prompt{}, err
	}
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	id := fmt.Sprintf("p_%d_%d", time.Now().UnixNano(), saveSeq.Add(1))
	meta, err := yaml.Marshal(struct {
		ID        string   `yaml:"id"`
		Title     string   `yaml:"title"`
		Category  string   `yaml:"category"`
		Tags      []string `yaml:"tags"`
		Version   int      `yaml:"version"`
		CreatedAt string   `yaml:"createdAt"`
		UpdatedAt string   `yaml:"updatedAt,omitempty"`
	}{
		ID: id, Title: title, Category: category, Tags: tags,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return Prompt{}, err
	}
	content := append([]byte("---\n"), meta...)
	content = append(content, []byte("---\n\n"+body+"\n")...)

	path := filepath.Join(dir, id+"-v1.md")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return Prompt{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return Prompt{}, err
	}
	return Prompt{
		ID:       id,
		Title:    title,
		Category: category,
		Tags:     tags,
		Version:  1,
		Body:     body,
	}, nil
}

// categoryDir 把分类名映射到目录（与主程序 promptCategoryDir 同样的切分/校验规则）。
func categoryDir(root, category string) (string, error) {
	parts := strings.FieldsFunc(category, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		parts = []string{"未分类"}
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, ":") {
			return "", errors.New("xinhelper: 分类名不合法")
		}
	}
	return filepath.Join(append([]string{root}, parts...)...), nil
}

// idAndVersionFromName 从文件名 <id>-v<N>.md 里取 id 与版本。
func idAndVersionFromName(path string) (string, int) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if m := versionSuffix.FindStringSubmatch(name); m != nil {
		n, _ := strconv.Atoi(m[1])
		return strings.TrimSuffix(name, m[0]), n
	}
	return name, 1
}
