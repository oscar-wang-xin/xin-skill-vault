// Package promptmd 是提示词 Markdown 文件的唯一解析来源。
//
// 主程序（internal/vault）和 MCP server（internal/mcpserver）都从这里读提示词，
// 避免两份 frontmatter 规则各写一遍、日久走偏。
//
// 提示词的数据源是磁盘上的 .md 文件，数据库只做索引。
// 文件布局：<promptRoot>/<分类>/<id>-v<N>.md。
package promptmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Uncategorized 是「没有分类」时用的目录名与展示名。
// 前端 lib/categories.ts 的 UNCATEGORIZED 必须与这里一致。
const Uncategorized = "未分类"

// Frontmatter 是 .md 文件头部的元数据，字段名与已有文件保持一致。
type Frontmatter struct {
	ID        string     `yaml:"id"`
	Title     string     `yaml:"title"`
	Category  string     `yaml:"category"`
	Tags      StringList `yaml:"tags"`
	Version   int        `yaml:"version"`
	CreatedAt string     `yaml:"createdAt"`
	// UpdatedAt 是这个版本最后一次写入的时间。各版本各不相同，
	// 与 CreatedAt（提示词创建时间，各版本相同）分开记。
	UpdatedAt string `yaml:"updatedAt,omitempty"`
	// Pinned 标记置顶版本。同一提示词最多一个版本为 true。
	Pinned bool `yaml:"pinned,omitempty"`
}

// StringList 兼容 tags: "a, b" 与 tags: [a, b] 两种写法。
type StringList []string

func (s *StringList) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var single string
		if err := node.Decode(&single); err != nil {
			return err
		}
		parts := strings.FieldsFunc(single, func(r rune) bool { return r == ',' || r == '，' })
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if v := strings.TrimSpace(part); v != "" {
				out = append(out, v)
			}
		}
		*s = out
		return nil
	}
	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}
	*s = list
	return nil
}

// File 是从磁盘读出来的一个提示词版本。
type File struct {
	ID        string
	Title     string
	Category  string
	Tags      []string
	Version   int
	Body      string
	FilePath  string
	Hash      string
	ModTime   time.Time
	CreatedAt string
	UpdatedAt string
	Pinned    bool
	// CategoryDeclared 表示 category 是文件里明确写的，而不是从目录名推出来的。
	// 收件箱导入时靠它决定「根目录下的文件该算未分类还是照抄目录名」。
	CategoryDeclared bool
}

// Parse 读取并解析一个 .md 文件。
//
// 符号链接一律拒绝：入口用 Lstat 判定，绝不跟随链接读到提示词目录之外的文件。
func Parse(path string) (File, error) {
	out := File{FilePath: path}
	info, err := os.Lstat(path)
	if err != nil {
		return out, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return out, fmt.Errorf("refusing to follow symlink: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	out.Hash = HashBytes(raw)
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	body := text
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---\n"); end >= 0 {
			metaRaw := text[4 : 4+end]
			body = text[4+end+5:]
			var meta Frontmatter
			if err := yaml.Unmarshal([]byte(metaRaw), &meta); err != nil {
				return out, fmt.Errorf("frontmatter 不合法: %w", err)
			}
			out.ID = strings.TrimSpace(meta.ID)
			if out.ID != "" && !SafeID(out.ID) {
				// frontmatter 里的 ID 会拼进版本文件名，带路径的 ID 不能采用；
				// 退回文件名推出的 ID，文件本身仍然照常可读。
				out.ID = ""
			}
			out.Title = strings.TrimSpace(meta.Title)
			out.Category = strings.TrimSpace(meta.Category)
			out.Tags = []string(meta.Tags)
			out.Version = meta.Version
			out.CreatedAt = strings.TrimSpace(meta.CreatedAt)
			out.UpdatedAt = strings.TrimSpace(meta.UpdatedAt)
			out.Pinned = meta.Pinned
		}
	}
	out.Body = strings.TrimSpace(body)
	if out.ID == "" {
		out.ID = IDFromName(path)
	}
	if out.Version <= 0 {
		out.Version = VersionFromName(path)
	}
	if out.Category == "" {
		out.Category = filepath.Base(filepath.Dir(path))
	} else {
		out.CategoryDeclared = true
	}
	if out.Title == "" {
		out.Title = out.ID
	}
	out.ModTime = info.ModTime()
	return out, nil
}

// IDFromName 从 <id>-vN.md 里取出 id。
func IDFromName(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	if idx := strings.LastIndex(name, "-v"); idx > 0 {
		return name[:idx]
	}
	return name
}

// VersionFromName 从文件名取出版本号，取不到就是 1。
func VersionFromName(path string) int {
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	idx := strings.LastIndex(name, "-v")
	if idx < 0 {
		return 1
	}
	version := 0
	for _, r := range name[idx+2:] {
		if r < '0' || r > '9' {
			return 1
		}
		version = version*10 + int(r-'0')
	}
	if version <= 0 {
		return 1
	}
	return version
}

// VersionTag 返回 vN 这种版本标签。
func VersionTag(version int) string {
	return "v" + strconv.Itoa(version)
}

// HashBytes 返回文件内容的 SHA-256 十六进制串。
func HashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// SafeID 校验 ID 是否可以安全地拼成 <id>-vN.md 文件名。
func SafeID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	if strings.HasPrefix(id, ".") || strings.HasSuffix(id, ".") {
		return false
	}
	if strings.ContainsAny(id, `\/:*?"<>|`) {
		return false
	}
	for _, r := range id {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
