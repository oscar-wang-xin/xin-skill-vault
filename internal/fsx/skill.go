package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// ReadSkillWorkers 是扫描时并发读取目录的数量。
//
// 每个技能目录都要遍历文件算哈希，串行读取时上百个目录会占掉九成扫描时间；
// 并发只改变读取的先后，不改变任何一个目录的结果。
// 跟随 CPU 核数但封顶 8：实测 16 并发只快几个毫秒，这一步卡在磁盘与
// 杀毒软件的实时扫描上，再多开线程没有收益。
var ReadSkillWorkers = min(runtime.GOMAXPROCS(0), 8)

// SkillRead 是一次 ReadSkill 的结果，Dir 为传入的目录。
type SkillRead struct {
	Dir  string
	Meta SkillMeta
	Err  error
}

// SkillCacheLookup 按目录返回上次扫描留下的指纹与内容哈希。
//
// 目录不存在于索引时返回空串；空指纹一定会触发全量哈希。
type SkillCacheLookup func(dir string) (fingerprint, hash string)

// ReadSkills 并发读取多个技能目录，返回顺序与 dirs 一致。
//
// cache 可为 nil；命中缓存时跳过文件内容读取，只做目录遍历与 frontmatter 解析。
func ReadSkills(dirs []string, workers int, cache SkillCacheLookup) []SkillRead {
	if workers < 1 {
		workers = 1
	}
	out := make([]SkillRead, len(dirs))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, dir string) {
			defer wg.Done()
			defer func() { <-sem }()
			fingerprint, hash := "", ""
			if cache != nil {
				fingerprint, hash = cache(dir)
			}
			meta, err := ReadSkillWithCache(dir, fingerprint, hash)
			out[i] = SkillRead{Dir: dir, Meta: meta, Err: err}
		}(i, dir)
	}
	wg.Wait()
	return out
}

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
	// Fingerprint 是目录指纹：文件数、总大小、最大修改时间。
	Fingerprint string
	ModTime     time.Time
	Disabled    bool
	// Requires 是技能在 frontmatter 里声明的依赖技能 slug。
	//
	// 只认显式声明：正文里出现别的技能名通常只是举例，按名字模糊匹配会大面积误报。
	Requires []string
}

type frontmatter struct {
	Name        string     `yaml:"name"`
	Description string     `yaml:"description"`
	Version     string     `yaml:"version"`
	Tags        stringList `yaml:"tags"`
	// Requires 声明依赖的技能 slug：requires: [a, b] 或 requires: "a, b"。
	Requires stringList `yaml:"requires"`
	Metadata struct {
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

// ReadSkill 读取一个技能目录；不命中缓存，总是重算内容哈希。
func ReadSkill(dir string) (SkillMeta, error) {
	return ReadSkillWithCache(dir, "", "")
}

// ReadSkillWithCache 读取技能目录，指纹与上次一致时复用 hash。
//
// 指纹只覆盖文件数、总大小与最大修改时间：内容变了但这三个值都没变的情况
// （例如同尺寸原地改写且修改时间被保留）无法识别，属于可接受的取舍。
func ReadSkillWithCache(dir, fingerprint, hash string) (SkillMeta, error) {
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
	fp, size, files, err := DirFingerprint(resolved)
	if err != nil {
		return SkillMeta{}, err
	}
	meta.Fingerprint = fp
	meta.SizeBytes = size
	meta.FileCount = files
	if hash != "" && fingerprint == fp {
		meta.Hash = hash
	} else {
		sum, _, _, err := hashDir(resolved)
		if err != nil {
			return SkillMeta{}, err
		}
		meta.Hash = sum
	}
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
	var requires []string
	for _, raw := range fm.Requires {
		if slug := strings.TrimSpace(raw); slug != "" {
			requires = append(requires, slug)
		}
	}
	return SkillMeta{
		Name:        strings.TrimSpace(fm.Name),
		Description: strings.TrimSpace(fm.Description),
		Version:     strings.TrimSpace(version),
		Tags:        tags,
		Requires:    requires,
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

// DirFingerprint 汇总目录结构：文件数、总大小、最大修改时间。
//
// 与 hashDir 使用同一套跳过规则（.git、node_modules、符号链接、.DS_Store），
// 保证「指纹一致」与「内容哈希一致」在绝大多数情况下同进同退。
// 不读文件内容，只做目录遍历与 stat，因此比全量哈希便宜得多。
func DirFingerprint(root string) (string, int64, int, error) {
	var (
		size     int64
		files    int
		maxMtime int64
	)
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
		size += info.Size()
		files++
		if mtime := info.ModTime().UnixNano(); mtime > maxMtime {
			maxMtime = mtime
		}
		return nil
	})
	if err != nil {
		return "", 0, 0, fmt.Errorf("fingerprint skill dir: %w", err)
	}
	return fmt.Sprintf("%d:%d:%d", files, size, maxMtime), size, files, nil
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
