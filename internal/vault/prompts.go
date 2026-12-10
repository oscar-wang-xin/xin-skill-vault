package vault

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 提示词的数据源是磁盘上的 .md 文件，数据库只做索引。
//
// 这样手工用编辑器改文件不会被应用覆盖，也不需要双向同步：
// 每次读取列表时比对文件的 mtime 与内容哈希，变了就刷新索引。

// promptFrontmatter 是 .md 文件头部的元数据，字段名与已有文件保持一致。
type promptFrontmatter struct {
	ID        string     `yaml:"id"`
	Title     string     `yaml:"title"`
	Category  string     `yaml:"category"`
	Tags      stringList `yaml:"tags"`
	Version   int        `yaml:"version"`
	CreatedAt string     `yaml:"createdAt"`
}

// promptFile 是从磁盘读出来的一个提示词版本。
type promptFile struct {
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
}

// promptCacheEntry 记录一次解析结果及其依据的文件状态。
//
// 用 mtime + 文件大小判断是否还能复用：任一项变化就重新读取解析。
// 大小相同而内容不同、且 mtime 也未变的极端情况不会命中，因为改文件必然更新 mtime。
type promptCacheEntry struct {
	modTime time.Time
	size    int64
	item    promptFile
}

// parsePromptFileCached 优先复用上次解析结果，文件未变时不读磁盘。
func (s *Service) parsePromptFileCached(path string, info os.FileInfo) (promptFile, error) {
	s.promptMu.Lock()
	entry, ok := s.promptCache[path]
	s.promptMu.Unlock()

	if ok && entry.size == info.Size() && entry.modTime.Equal(info.ModTime()) {
		return entry.item, nil
	}

	item, err := parsePromptFile(path)
	if err != nil {
		return item, err
	}
	s.promptMu.Lock()
	if s.promptCache == nil {
		s.promptCache = map[string]promptCacheEntry{}
	}
	s.promptCache[path] = promptCacheEntry{modTime: info.ModTime(), size: info.Size(), item: item}
	s.promptMu.Unlock()
	return item, nil
}

// prunePromptCache 丢弃已不存在的文件，防止缓存随删改无限增长。
func (s *Service) prunePromptCache(seen map[string]bool) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	for path := range s.promptCache {
		if !seen[path] {
			delete(s.promptCache, path)
		}
	}
}

// parsePromptFile 解析 <id>-vN.md：frontmatter 与正文分开。
func parsePromptFile(path string) (promptFile, error) {
	out := promptFile{FilePath: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	out.Hash = hashBytes(raw)
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	body := text
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---\n"); end >= 0 {
			metaRaw := text[4 : 4+end]
			body = text[4+end+5:]
			var meta struct {
				ID        string     `yaml:"id"`
				Title     string     `yaml:"title"`
				Category  string     `yaml:"category"`
				Tags      stringList `yaml:"tags"`
				Version   int        `yaml:"version"`
				CreatedAt string     `yaml:"createdAt"`
			}
			if err := yaml.Unmarshal([]byte(metaRaw), &meta); err != nil {
				return out, fmt.Errorf("frontmatter 不合法: %w", err)
			}
			out.ID = strings.TrimSpace(meta.ID)
			out.Title = strings.TrimSpace(meta.Title)
			out.Category = strings.TrimSpace(meta.Category)
			out.Tags = []string(meta.Tags)
			out.Version = meta.Version
			out.CreatedAt = strings.TrimSpace(meta.CreatedAt)
		}
	}
	out.Body = strings.TrimSpace(body)
	if out.ID == "" {
		out.ID = promptIDFromName(path)
	}
	if out.Version <= 0 {
		out.Version = promptVersionFromName(path)
	}
	if out.Category == "" {
		out.Category = filepath.Base(filepath.Dir(path))
	}
	if out.Title == "" {
		out.Title = out.ID
	}
	if info, err := os.Stat(path); err == nil {
		out.ModTime = info.ModTime()
	}
	return out, nil
}

// promptIDFromName 从 <id>-vN.md 里取出 id。
func promptIDFromName(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	if idx := strings.LastIndex(name, "-v"); idx > 0 {
		return name[:idx]
	}
	return name
}

// promptVersionFromName 从文件名取出版本号，取不到就是 1。
func promptVersionFromName(path string) int {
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

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// scanPromptFiles 遍历提示词根目录，按 id 归集所有版本。
func (s *Service) scanPromptFiles() (map[string][]promptFile, error) {
	root := s.promptRoot()
	out := map[string][]promptFile{}
	if strings.TrimSpace(root) == "" {
		return out, nil
	}
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		seen[path] = true
		item, err := s.parsePromptFileCached(path, info)
		if err != nil || item.ID == "" {
			return nil
		}
		out[item.ID] = append(out[item.ID], item)
		return nil
	})
	if err != nil {
		return out, err
	}
	// 目录里已删除的文件不再占缓存
	s.prunePromptCache(seen)
	for id := range out {
		sort.SliceStable(out[id], func(i, j int) bool {
			return out[id][i].Version > out[id][j].Version
		})
	}
	return out, nil
}

// syncPromptIndex 把磁盘上发现的版本写进索引。
//
// 只在文件的 mtime 或哈希与库里记录不一致时才写，避免每次都动数据库。
func (s *Service) syncPromptIndex(files map[string][]promptFile) error {
	if s.conn == nil {
		return nil
	}
	known := map[string]string{}
	rows, err := s.conn.Query("SELECT id, COALESCE(hash,'') FROM prompt_versions")
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取提示词版本索引失败", err)
	}
	for rows.Next() {
		var id, hash string
		if err := rows.Scan(&id, &hash); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析提示词版本索引失败", err)
		}
		known[id] = hash
	}
	rows.Close()

	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始提示词索引事务失败", err)
	}
	defer tx.Rollback()

	for id, versions := range files {
		if len(versions) == 0 {
			continue
		}
		latest := versions[0]
		for _, v := range versions {
			versionID := fmt.Sprintf("%s-v%d", id, v.Version)
			if known[versionID] == v.Hash {
				continue
			}
			tags, _ := json.Marshal(v.Tags)
			if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, note, file_path, hash, created_at)
VALUES (?, ?, ?, ?, ?, ?, '', ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  title = excluded.title, category = excluded.category, tags = excluded.tags,
  file_path = excluded.file_path, hash = excluded.hash`,
				versionID, id, fmt.Sprintf("v%d", v.Version), v.Title, v.Category,
				string(tags), v.FilePath, v.Hash, promptVersionTime(v),
			); err != nil {
				return ipc.Wrap(ipc.CodeDB, "写入提示词版本索引失败", err)
			}
		}
		tags, _ := json.Marshal(latest.Tags)
		createdAt := latest.CreatedAt
		if createdAt == "" {
			createdAt = promptVersionTime(latest)
		}
		if _, err := tx.Exec(`INSERT INTO prompts (id, title, category, version, tags, file_path, current_hash, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  title = excluded.title, category = excluded.category, version = excluded.version,
  tags = excluded.tags, file_path = excluded.file_path, current_hash = excluded.current_hash,
  updated_at = excluded.updated_at`,
			id, latest.Title, latest.Category, latest.Version, string(tags),
			latest.FilePath, latest.Hash, createdAt, promptVersionTime(latest),
		); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入提示词索引失败", err)
		}
	}
	return tx.Commit()
}

// promptVersionTime 用文件修改时间兜底，保证索引里的时间稳定可排序。
func promptVersionTime(v promptFile) string {
	if v.CreatedAt != "" {
		return v.CreatedAt
	}
	if !v.ModTime.IsZero() {
		return v.ModTime.UTC().Format(time.RFC3339)
	}
	return time.Now().UTC().Format(time.RFC3339)
}

// ListPrompts 以文件为准返回提示词；顺带把变化同步进索引。
func (s *Service) ListPrompts() ([]ipc.PromptDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	files, err := s.scanPromptFiles()
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	if err := s.syncPromptIndex(files); err != nil {
		return nil, err
	}

	out := make([]ipc.PromptDTO, 0, len(files))
	for id, versions := range files {
		if len(versions) == 0 {
			continue
		}
		latest := versions[0]
		p := ipc.PromptDTO{
			ID:        id,
			Title:     latest.Title,
			Category:  latest.Category,
			Body:      latest.Body,
			Tags:      latest.Tags,
			Version:   latest.Version,
			FilePath:  latest.FilePath,
			CreatedAt: promptVersionTime(latest),
			UpdatedAt: promptVersionTime(latest),
			Versions:  []ipc.PromptVersionDTO{},
		}
		if p.Tags == nil {
			p.Tags = []string{}
		}
		for _, v := range versions {
			p.Versions = append(p.Versions, ipc.PromptVersionDTO{
				Tag:      fmt.Sprintf("v%d", v.Version),
				Title:    v.Title,
				Category: v.Category,
				Body:     v.Body,
				Tags:     nonNilTags(v.Tags),
				At:       promptVersionTime(v),
			})
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

func nonNilTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func (s *Service) promptRoot() string {
	root := s.configSnapshot().PromptRoot
	if strings.TrimSpace(root) != "" {
		return root
	}
	return appdir.At(s.paths.Home).Prompts
}

// writePromptVersion 把版本写到 <promptRoot>/<category>/<id>-vN.md。
func (s *Service) writePromptVersion(id string, version int, title, category string, tags []string, body, createdAt string) (string, string, error) {
	root := s.promptRoot()
	dir, err := promptCategoryDir(root, category)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("create prompt dir: %w", err)
	}
	tag := fmt.Sprintf("v%d", version)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.md", id, tag))
	meta, err := yaml.Marshal(promptFrontmatter{
		ID: id, Title: title, Category: category, Tags: tags, Version: version, CreatedAt: createdAt,
	})
	if err != nil {
		return "", "", err
	}
	content := append([]byte("---\n"), meta...)
	content = append(content, []byte("---\n\n"+body+"\n")...)
	if err := fsx.WriteFileAtomic(path, content, 0o600); err != nil {
		return "", "", fmt.Errorf("write prompt file: %w", err)
	}
	return path, hashBytes(content), nil
}

// removePromptVersionFile 删掉旧版本文件，用于回退当前版本。
func removePromptVersionFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	_ = os.Remove(path)
}

func promptCategoryDir(root, category string) (string, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		category = "未分类"
	}
	parts := strings.FieldsFunc(category, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		parts = []string{"未分类"}
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, ":") {
			return "", ipc.NewError(ipc.CodeInvalidArg, "分类名不合法")
		}
	}
	return filepath.Join(append([]string{root}, parts...)...), nil
}

// CreatePrompt 新建提示词：先落文件，再写索引。
func (s *Service) CreatePrompt(req ipc.CreatePromptRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" || body == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "标题和正文都不能为空")
	}
	id := fmt.Sprintf("p_%d_%d", time.Now().UnixNano(), promptIDSeq.Add(1))
	now := time.Now().UTC().Format(time.RFC3339)
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "未分类"
	}
	filePath, hash, err := s.writePromptVersion(id, 1, title, category, tags, body, now)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
	}
	tagJSON, _ := json.Marshal(tags)
	tx, err := s.conn.Begin()
	if err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "开始提示词事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO prompts (id, title, category, version, tags, file_path, current_hash, created_at, updated_at)
VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?)`, id, title, category, string(tagJSON), filePath, hash, now, now); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "创建提示词失败", err)
	}
	if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, note, file_path, hash, created_at)
VALUES (?, ?, 'v1', ?, ?, ?, '', ?, ?, ?)`, id+"-v1", id, title, category, string(tagJSON), filePath, hash, now); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "写入提示词版本失败", err)
	}
	if err := tx.Commit(); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "提交提示词失败", err)
	}
	out = ipc.PromptDTO{ID: id, Title: title, Category: category, Body: body, Tags: tags, Version: 1, FilePath: filePath, CreatedAt: now, UpdatedAt: now}
	out.Versions = []ipc.PromptVersionDTO{{Tag: "v1", At: now, Title: title, Category: category, Body: body, Tags: tags}}
	return out, nil
}

// UpdatePrompt 追加新版本并更新索引；旧版本文件保留作历史。
func (s *Service) UpdatePrompt(req ipc.UpdatePromptRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var currentVersion int
	var createdAt string
	if err := s.conn.QueryRow("SELECT version, created_at FROM prompts WHERE id = ?", req.ID).Scan(&currentVersion, &createdAt); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" || body == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "标题和正文都不能为空")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "未分类"
	}
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	tagJSON, _ := json.Marshal(tags)
	now := time.Now().UTC().Format(time.RFC3339)

	// 默认原地保存：覆盖 Tag 指向的版本，标题/分类/正文/标签都写进同一个文件。
	// 只有显式要求新版本时才递增版本号，避免每次保存都堆出一个新版本。
	if !req.NewVersion {
		version := currentVersion
		if tag := strings.TrimSpace(req.Tag); tag != "" {
			parsed, err := parsePromptTag(tag)
			if err != nil {
				return out, err
			}
			version = parsed
		}
		return s.overwritePromptVersion(req.ID, version, title, category, tags, body, createdAt, string(tagJSON), now)
	}

	next := currentVersion + 1
	filePath, hash, err := s.writePromptVersion(req.ID, next, title, category, tags, body, createdAt)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
	}
	tx, err := s.conn.Begin()
	if err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "开始提示词事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE prompts SET title = ?, category = ?, tags = ?, version = ?, updated_at = ?, file_path = ?, current_hash = ? WHERE id = ?",
		title, category, string(tagJSON), next, now, filePath, hash, req.ID); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "更新提示词失败", err)
	}
	if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, note, file_path, hash, created_at)
VALUES (?, ?, ?, ?, ?, ?, '', ?, ?, ?)`, fmt.Sprintf("%s-v%d", req.ID, next), req.ID, fmt.Sprintf("v%d", next), title, category, string(tagJSON), filePath, hash, now); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "写入提示词版本失败", err)
	}
	if err := tx.Commit(); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "提交提示词更新失败", err)
	}
	return s.promptByID(req.ID)
}

// overwritePromptVersion 原地重写一个已存在的版本，不新增版本记录。
//
// 文件是唯一数据源，所以先写文件再改索引；分类变化时旧文件要删掉，
// 否则同一个版本会在两个分类目录里各留一份。
func (s *Service) overwritePromptVersion(id string, version int, title, category string, tags []string, body, createdAt, tagJSON, now string) (ipc.PromptDTO, error) {
	var out ipc.PromptDTO
	var oldPath string
	tag := fmt.Sprintf("v%d", version)
	if err := s.conn.QueryRow("SELECT COALESCE(file_path,'') FROM prompt_versions WHERE prompt_id = ? AND tag = ?", id, tag).Scan(&oldPath); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词版本不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}

	filePath, hash, err := s.writePromptVersion(id, version, title, category, tags, body, createdAt)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
	}

	tx, err := s.conn.Begin()
	if err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "开始提示词事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE prompt_versions SET title = ?, category = ?, tags = ?, file_path = ?, hash = ? WHERE prompt_id = ? AND tag = ?`,
		title, category, tagJSON, filePath, hash, id, tag); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "更新提示词版本失败", err)
	}
	// 当前版本是最新版本时，提示词本身的信息也要跟着走。
	if _, err := tx.Exec("UPDATE prompts SET title = ?, category = ?, tags = ?, file_path = ?, current_hash = ?, updated_at = ? WHERE id = ? AND version = ?",
		title, category, tagJSON, filePath, hash, now, id, version); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "更新提示词失败", err)
	}
	if err := tx.Commit(); err != nil {
		removePromptVersionFile(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "提交提示词更新失败", err)
	}
	// 分类变了，旧路径的文件不再属于这个版本。
	if strings.TrimSpace(oldPath) != "" && filepath.Clean(oldPath) != filepath.Clean(filePath) {
		removePromptVersionFile(oldPath)
	}
	return s.promptByID(id)
}

// promptByID 从列表里取单条提示词，顺手把磁盘扫描结果同步给索引。
func (s *Service) promptByID(id string) (ipc.PromptDTO, error) {
	list, err := s.ListPrompts()
	if err != nil {
		return ipc.PromptDTO{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return ipc.PromptDTO{}, nil
}

// parsePromptTag 把 "v3" 解析成 3。
func parsePromptTag(tag string) (int, error) {
	trimmed := strings.TrimSpace(tag)
	if !strings.HasPrefix(trimmed, "v") {
		return 0, ipc.NewError(ipc.CodeInvalidArg, "版本号格式不正确")
	}
	version, err := strconv.Atoi(strings.TrimPrefix(trimmed, "v"))
	if err != nil || version <= 0 {
		return 0, ipc.NewError(ipc.CodeInvalidArg, "版本号格式不正确")
	}
	return version, nil
}

// DeletePromptVersion 删掉一个历史版本；当前版本不能删，删了就没数据源了。
func (s *Service) DeletePromptVersion(req ipc.DeletePromptVersionRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var promptID, filePath, tag string
	if err := s.conn.QueryRow(`SELECT p.id, COALESCE(pv.file_path,''), pv.tag
FROM prompt_versions pv JOIN prompts p ON p.id = pv.prompt_id
WHERE pv.prompt_id = ? AND pv.tag = ?`, req.PromptID, req.Tag).Scan(&promptID, &filePath, &tag); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词版本不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}
	// 至少留一个版本：文件是唯一数据源，删光了提示词就没有内容了。
	var remaining int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", promptID).Scan(&remaining); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取版本数量失败", err)
	}
	if remaining <= 1 {
		return out, ipc.NewError(ipc.CodeInvalidArg, "不能删除最后一个版本")
	}
	if _, err := s.conn.Exec("DELETE FROM prompt_versions WHERE prompt_id = ? AND tag = ?", promptID, tag); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "删除提示词版本失败", err)
	}
	removePromptVersionFile(filePath)
	list, err := s.ListPrompts()
	if err != nil {
		return out, err
	}
	for _, p := range list {
		if p.ID == promptID {
			return p, nil
		}
	}
	return out, nil
}

// DeletePrompt 删除提示词及其全部版本文件。
func (s *Service) DeletePrompt(id string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var count int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompts WHERE id = ?", id).Scan(&count); err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}
	if count == 0 {
		return ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	}
	var paths []string
	rows, err := s.conn.Query("SELECT COALESCE(file_path,'') FROM prompt_versions WHERE prompt_id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析提示词版本失败", err)
		}
		if path != "" {
			paths = append(paths, path)
		}
	}
	rows.Close()
	if _, err := s.conn.Exec("DELETE FROM prompts WHERE id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除提示词失败", err)
	}
	for _, path := range paths {
		removePromptVersionFile(path)
	}
	return nil
}

func decodeTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || tags == nil {
		return []string{}
	}
	return tags
}

// stringList 兼容 tags: "a, b" 与 tags: [a, b] 两种写法。
type stringList []string

func (s *stringList) UnmarshalYAML(node *yaml.Node) error {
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

var promptIDSeq atomic.Uint64
