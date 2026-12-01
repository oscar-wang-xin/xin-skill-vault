package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ErrNoSkillFile 表示目录里没有 SKILL.md。
var ErrNoSkillFile = fmt.Errorf("SKILL.md not found")

// SkillMeta 是扫描一个技能目录得到的只读元数据。
type SkillMeta struct {
	Slug        string
	Name        string
	Description string
	Version     string
	Tags        []string
	Path        string
	SizeBytes   int64
	FileCount   int
	Hash        string
	ModTime     time.Time
	Disabled    bool
}

type frontmatter struct {
	Name        string     `yaml:"name"`
	Description string     `yaml:"description"`
	Version     string     `yaml:"version"`
	Tags        stringList `yaml:"tags"`
	Metadata    struct {
		Version string     `yaml:"version"`
		Tags    stringList `yaml:"tags"`
	} `yaml:"metadata"`
}

// stringList 兼容 tags: "a, b" 与 tags: [a, b] 两种写法。
type stringList []string

func (s *stringList) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		var raw string
		if err := node.Decode(&raw); err != nil {
			return err
		}
		for _, part := range strings.Split(raw, ",") {
			if v := strings.TrimSpace(part); v != "" {
				*s = append(*s, v)
			}
		}
	case yaml.SequenceNode:
		var list []string
		if err := node.Decode(&list); err != nil {
			return err
		}
		*s = list
	}
	return nil
}

// ReadSkill 读取技能目录的元数据与内容指纹；只读，不修改任何文件。
func ReadSkill(dir string) (SkillMeta, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return SkillMeta{}, fmt.Errorf("read skill dir: %w", err)
	}

	var skillFile string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), "SKILL.md") {
			skillFile = filepath.Join(dir, entry.Name())
			break
		}
	}
	if skillFile == "" {
		return SkillMeta{}, ErrNoSkillFile
	}

	raw, err := os.ReadFile(skillFile)
	if err != nil {
		return SkillMeta{}, fmt.Errorf("read SKILL.md: %w", err)
	}
	meta, err := ParseFrontmatter(raw)
	if err != nil {
		return SkillMeta{}, err
	}

	slug := filepath.Base(dir)
	meta.Slug = slug
	if meta.Name == "" {
		meta.Name = slug
	}
	meta.Path = dir
	if info, err := os.Stat(skillFile); err == nil {
		meta.ModTime = info.ModTime()
	}

	// Agent 目录里的技能经常是 junction / symlink；哈希必须落在真实目录上，
	// 否则 WalkDir 会把链接根目录当成普通文件读取并报错。
	resolved := dir
	if target, readErr := os.Readlink(dir); readErr == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(dir), target)
		}
		resolved = target
	}
	if value, resolveErr := filepath.EvalSymlinks(resolved); resolveErr == nil {
		resolved = value
	}
	hash, size, files, err := hashDir(resolved)
	if err != nil {
		return SkillMeta{}, err
	}
	meta.Hash = hash
	meta.SizeBytes = size
	meta.FileCount = files
	meta.Tags = dedupe(meta.Tags)
	return meta, nil
}

// ParseFrontmatter 解析 SKILL.md 头部的 YAML。
func ParseFrontmatter(raw []byte) (SkillMeta, error) {
	text := strings.TrimPrefix(string(raw), "\ufeff")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return SkillMeta{}, fmt.Errorf("frontmatter: missing opening ---")
	}

	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return SkillMeta{}, fmt.Errorf("frontmatter: missing closing ---")
	}

	var fm frontmatter
	body := dedupeTopLevelKeys(lines[1:end])
	if err := yaml.Unmarshal([]byte(strings.Join(body, "\n")), &fm); err != nil {
		return SkillMeta{}, fmt.Errorf("frontmatter: %w", err)
	}
	version := fm.Version
	if version == "" {
		version = fm.Metadata.Version
	}
	tags := append([]string{}, fm.Tags...)
	tags = append(tags, fm.Metadata.Tags...)
	return SkillMeta{
		Name:        strings.TrimSpace(fm.Name),
		Description: strings.TrimSpace(fm.Description),
		Version:     strings.TrimSpace(version),
		Tags:        tags,
	}, nil
}

var skipDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
}

func hashDir(root string) (string, int64, int, error) {
	hasher := sha256.New()
	var size int64
	files := 0

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && skipDirs[entry.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Name() == ".DS_Store" {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		_, _ = io.WriteString(hasher, rel)
		_, _ = hasher.Write([]byte{0})

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		if _, err := io.Copy(hasher, file); err != nil {
			file.Close()
			return err
		}
		file.Close()
		size += info.Size()
		files++
		return nil
	})
	if err != nil {
		return "", 0, 0, fmt.Errorf("hash skill dir: %w", err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, files, nil
}

// dedupeTopLevelKeys 容忍重复的顶层 key：保留第一次出现的块，跳过后续同名块。
// 有些历史技能文件的 frontmatter 里重复写了 category，严格 YAML 会拒绝整份文件，
// 但这类重复不影响我们需要的 name / description / version / tags。
func dedupeTopLevelKeys(lines []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(lines))
	skip := false
	for _, line := range lines {
		key, top := topLevelKey(line)
		if top {
			if seen[key] {
				skip = true
				continue
			}
			seen[key] = true
			skip = false
		}
		if skip {
			continue
		}
		out = append(out, line)
	}
	return out
}

func topLevelKey(line string) (string, bool) {
	if line == "" || line[0] == ' ' || line[0] == '	' || line[0] == '#' {
		return "", false
	}
	idx := strings.IndexByte(line, ':')
	if idx <= 0 {
		return "", false
	}
	key := strings.TrimSpace(line[:idx])
	if key == "" || strings.ContainsAny(key, " 	\"'[]{}") {
		return "", false
	}
	return key, true
}

func dedupe(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
