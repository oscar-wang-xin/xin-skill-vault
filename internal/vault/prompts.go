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
	// UpdatedAt 是这个版本最后一次写入的时间。各版本各不相同，
	// 与 CreatedAt（提示词创建时间，各版本相同）分开记。
	UpdatedAt string `yaml:"updatedAt,omitempty"`
	// Pinned 标记置顶版本。同一提示词最多一个版本为 true。
	Pinned bool `yaml:"pinned,omitempty"`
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
	UpdatedAt string
	Pinned    bool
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
				UpdatedAt string     `yaml:"updatedAt"`
				Pinned    bool       `yaml:"pinned"`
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
			out.UpdatedAt = strings.TrimSpace(meta.UpdatedAt)
			out.Pinned = meta.Pinned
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

// samePromptVersionContent 判断待保存版本和当前展示版本是否完全一致。
func samePromptVersionContent(current ipc.PromptDTO, title, category, body string, tags []string) bool {
	if current.Title != title || current.Category != category || current.Body != body || len(current.Tags) != len(tags) {
		return false
	}
	for i := range tags {
		if current.Tags[i] != tags[i] {
			return false
		}
	}
	return true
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
		// 置顶版本排最前，其余按版本号倒序。版本号本身不变，
		// 所以取消置顶后自然回落到原来的位置。
		sort.SliceStable(out[id], func(i, j int) bool {
			if out[id][i].Pinned != out[id][j].Pinned {
				return out[id][i].Pinned
			}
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

	// 索引是磁盘的镜像：手工删掉或改名文件后，对应记录要一起清掉。
	// 残留行会污染「至少留一个版本」的判断，也会让删除用到不存在的路径。
	present := make(map[string]bool, len(known))
	for id, versions := range files {
		for _, v := range versions {
			present[fmt.Sprintf("%s-v%d", id, v.Version)] = true
		}
	}
	for versionID := range known {
		if present[versionID] {
			continue
		}
		if _, err := tx.Exec("DELETE FROM prompt_versions WHERE id = ?", versionID); err != nil {
			return ipc.Wrap(ipc.CodeDB, "清理提示词版本索引失败", err)
		}
	}
	// 版本已经全没了的提示词行也清掉，避免列表里出现空壳。
	if _, err := tx.Exec("DELETE FROM prompts WHERE id NOT IN (SELECT DISTINCT prompt_id FROM prompt_versions)"); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理提示词索引失败", err)
	}

	for id, versions := range files {
		if len(versions) == 0 {
			continue
		}
		// versions[0] 是展示版本（可能被置顶），版本号列要取实际最大值，
		// 否则置顶 v1 时新建版本会算成 v2 而与已有版本撞号。
		display := versions[0]
		maxVersion := versions[0].Version
		for _, v := range versions {
			if v.Version > maxVersion {
				maxVersion = v.Version
			}
		}
		tags, _ := json.Marshal(display.Tags)
		// 先写提示词行，再写版本行：prompt_versions.prompt_id 是指向 prompts 的外键，
		// 顺序反了会让「导入」这类首次出现的新 ID 直接失败。
		// title/category/file_path 跟展示版本；version 列只用于新版本号递增，取最大值；
		// 时间按整条提示词算：created_at 取最早，updated_at 取最晚的那个版本。
		//（created_at 只在首次插入时写入，ON CONFLICT 不更新它。）
		if _, err := tx.Exec(`INSERT INTO prompts (id, title, category, version, tags, file_path, current_hash, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  title = excluded.title, category = excluded.category, version = excluded.version,
  tags = excluded.tags, file_path = excluded.file_path, current_hash = excluded.current_hash,
  updated_at = excluded.updated_at`,
			id, display.Title, display.Category, maxVersion, string(tags),
			display.FilePath, display.Hash, promptCreatedTime(versions), promptUpdatedTime(versions),
		); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入提示词索引失败", err)
		}
		for _, v := range versions {
			versionID := fmt.Sprintf("%s-v%d", id, v.Version)
			if known[versionID] == v.Hash {
				continue
			}
			versionTags, _ := json.Marshal(v.Tags)
			if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, note, file_path, hash, created_at)
VALUES (?, ?, ?, ?, ?, ?, '', ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  title = excluded.title, category = excluded.category, tags = excluded.tags,
  file_path = excluded.file_path, hash = excluded.hash`,
				versionID, id, fmt.Sprintf("v%d", v.Version), v.Title, v.Category,
				string(versionTags), v.FilePath, v.Hash, promptVersionTime(v),
			); err != nil {
				return ipc.Wrap(ipc.CodeDB, "写入提示词版本索引失败", err)
			}
		}
	}
	return tx.Commit()
}

// promptCreatedTime 返回提示词的创建时间。
//
// 各版本记的 createdAt 是同一个值，取最早的非空即可；都没有才退回版本时间。
func promptCreatedTime(versions []promptFile) string {
	best := ""
	for _, v := range versions {
		at := strings.TrimSpace(v.CreatedAt)
		if at == "" {
			continue
		}
		if best == "" || at < best {
			best = at
		}
	}
	if best != "" {
		return best
	}
	if len(versions) > 0 {
		return promptVersionTime(versions[0])
	}
	return ""
}

// promptUpdatedTime 返回提示词最后一次被改动的时间。
//
// 取所有版本里最晚的写入时间：新增或保存某个版本都算更新，
// 与卡片上展示的是哪一个版本无关。
func promptUpdatedTime(versions []promptFile) string {
	best := ""
	for _, v := range versions {
		at := promptVersionTime(v)
		if at > best {
			best = at
		}
	}
	return best
}

// promptVersionTime 返回一个版本的展示时间：优先它自己的写入时间。
//
// 老文件没有 updatedAt，退回文件 mtime —— 比 createdAt（提示词创建时间）更接近真实。
func promptVersionTime(v promptFile) string {
	if v.UpdatedAt != "" {
		return v.UpdatedAt
	}
	if !v.ModTime.IsZero() {
		return v.ModTime.UTC().Format(time.RFC3339)
	}
	if v.CreatedAt != "" {
		return v.CreatedAt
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

	pins, err := s.promptPins()
	if err != nil {
		return nil, err
	}

	out := make([]ipc.PromptDTO, 0, len(files))
	for id, versions := range files {
		if len(versions) == 0 {
			continue
		}
		// versions[0] 可能是置顶的旧版本，所以「最大版本号」要单独算：
		// 新版本号按它递增，否则置顶 v1 时新建的版本会撞号。
		maxVersion := versions[0].Version
		display := versions[0]
		for _, v := range versions {
			if v.Version > maxVersion {
				maxVersion = v.Version
			}
		}
		p := ipc.PromptDTO{
			ID:        id,
			Title:     display.Title,
			Category:  display.Category,
			Body:      display.Body,
			Tags:      display.Tags,
			Version:   maxVersion,
			FilePath:  display.FilePath,
			CreatedAt: promptCreatedTime(versions),
			UpdatedAt: promptUpdatedTime(versions),
			Versions:  []ipc.PromptVersionDTO{},
			Pinned:    pins[id] != "",
			PinnedAt:  pins[id],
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
				Pinned:   v.Pinned,
			})
		}
		out = append(out, p)
	}
	// 置顶的排最前，多条置顶按置顶时间倒序（最后置顶的在最上面），
	// 其余按更新时间倒序。
	// 时间戳相同的（同一秒建的多条）再按 id 倒序，否则列表顺序会随 map 遍历变化。
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if out[i].Pinned && out[i].PinnedAt != out[j].PinnedAt {
			return out[i].PinnedAt > out[j].PinnedAt
		}
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].ID > out[j].ID
	})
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
//
// pinned 只在置顶或取消置顶时由 setPromptPinned 沿用，普通保存保持原值。
func (s *Service) writePromptVersion(id string, version int, title, category string, tags []string, body, createdAt, updatedAt string) (string, string, error) {
	return s.writePromptVersionPinned(id, version, title, category, tags, body, createdAt, updatedAt, false)
}

// writePromptVersionPinned 与 writePromptVersion 相同，额外写入置顶标记。
//
// createdAt 是提示词创建时间（各版本相同），updatedAt 是这个版本最后一次写入的时间。
func (s *Service) writePromptVersionPinned(id string, version int, title, category string, tags []string, body, createdAt, updatedAt string, pinned bool) (string, string, error) {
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
		ID: id, Title: title, Category: category, Tags: tags, Version: version,
		CreatedAt: createdAt, UpdatedAt: updatedAt, Pinned: pinned,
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

// removePromptVersionFile 删掉旧版本文件，用于失败回滚等清理场景。
//
// 清理路径不关心结果，删不掉下次扫描也能发现；需要向用户确认结果的
// 删除动作统一走 removePromptVersionFileStrict。
func removePromptVersionFile(path string) {
	_ = removePromptVersionFileStrict(path)
}

// removePromptVersionFileStrict 删除一个版本文件，并返回失败原因。
//
// 文件是唯一数据源，删除失败必须让调用方知道：否则索引已清、文件还在，
// 下次扫描会让这条提示词「复活」。
func removePromptVersionFileStrict(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	err := os.Remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("%s: %w", path, err)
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
	// 新建提示词：创建时间与版本写入时间都是当下。
	filePath, hash, err := s.writePromptVersion(id, 1, title, category, tags, body, now, now)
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
		// 未指定版本时，覆盖界面上正在显示的那个版本（置顶优先），
		// 而不是版本号最大的那个 —— 置顶旧版本后两者不同，
		// 写错会把旧内容写进最新版本的文件。
		version := currentVersion
		if tag := strings.TrimSpace(req.Tag); tag != "" {
			parsed, err := parsePromptTag(tag)
			if err != nil {
				return out, err
			}
			version = parsed
		} else if files, scanErr := s.scanPromptFiles(); scanErr == nil {
			if versions := files[req.ID]; len(versions) > 0 {
				version = versions[0].Version
			}
		}
		return s.overwritePromptVersion(req.ID, version, title, category, tags, body, createdAt, string(tagJSON), now)
	}

	// 另存新版本前先和当前展示版本比对；完全一致就不制造空版本。
	current, err := s.promptByID(req.ID)
	if err != nil {
		return out, err
	}
	if samePromptVersionContent(current, title, category, body, tags) {
		return current, nil
	}

	next := current.Version + 1
	// 新建版本：创建时间沿用提示词的，写入时间是当下 —— 卡片「更新时间」靠它变化。
	filePath, hash, err := s.writePromptVersion(req.ID, next, title, category, tags, body, createdAt, now)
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
	// 覆盖内容不能顺带把置顶状态抹掉：置顶跟的是版本，不是内容。
	pinned := false
	if info, statErr := os.Stat(oldPath); statErr == nil {
		if existing, parseErr := s.parsePromptFileCached(oldPath, info); parseErr == nil {
			pinned = existing.Pinned
		}
	}

	// 覆盖保存：创建时间不动，写入时间更新为当下。
	filePath, hash, err := s.writePromptVersionPinned(id, version, title, category, tags, body, createdAt, now, pinned)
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

// promptPinTimeLayout 是置顶时间的存储格式。
//
// 定宽纳秒，字符串顺序即时间顺序：列表按置顶时间倒序排，直接比较字符串即可。
const promptPinTimeLayout = "2006-01-02T15:04:05.000000000Z"

// promptPins 读取提示词卡片的置顶时间。置顶是界面状态，不写进 .md。
func (s *Service) promptPins() (map[string]string, error) {
	out := map[string]string{}
	if s.conn == nil {
		return out, nil
	}
	rows, err := s.conn.Query("SELECT prompt_id, created_at FROM prompt_pins")
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词置顶失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "解析提示词置顶失败", err)
		}
		out[id] = at
	}
	return out, nil
}

// PinPrompt 设置或取消提示词卡片的置顶。
//
// 可以多条同时置顶；置顶的卡片排在列表最前，最后置顶的在最上面。
// 重复置顶一条已在顶部的卡片会刷新置顶时间，把它重新推到最前。
func (s *Service) PinPrompt(req ipc.PinPromptRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	// 确认提示词还在磁盘上，避免给已删除的条目留悬空记录。
	files, err := s.scanPromptFiles()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	if len(files[req.ID]) == 0 {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	}
	if req.Pinned {
		// 定宽纳秒：置顶时间要按字符串比较排序，RFC3339Nano 会省略末尾零，
		// 导致 "...00Z" 排在 "...00.5Z" 之后。
		now := time.Now().UTC().Format(promptPinTimeLayout)
		if _, err := s.conn.Exec(`
INSERT INTO prompt_pins (prompt_id, created_at) VALUES (?, ?)
ON CONFLICT(prompt_id) DO UPDATE SET created_at = excluded.created_at`, req.ID, now); err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "写入提示词置顶失败", err)
		}
	} else if _, err := s.conn.Exec("DELETE FROM prompt_pins WHERE prompt_id = ?", req.ID); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "取消提示词置顶失败", err)
	}
	return s.promptByID(req.ID)
}

// PinPromptVersion 设置或取消某个版本的置顶。
//
// 置顶版本是提示词卡片的默认展示内容，也排在版本列表最前面。
// 同一提示词最多一个置顶；设置新的置顶时，旧的自动取消。
func (s *Service) PinPromptVersion(req ipc.PinPromptVersionRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	version, err := parsePromptTag(req.Tag)
	if err != nil {
		return out, err
	}
	files, err := s.scanPromptFiles()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	versions := files[req.PromptID]
	if len(versions) == 0 {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	}

	var target *promptFile
	for i := range versions {
		if versions[i].Version == version {
			target = &versions[i]
			break
		}
	}
	if target == nil {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词版本不存在")
	}

	// 设置置顶时先清掉其他版本的置顶；取消置顶只动目标版本。
	for i := range versions {
		v := &versions[i]
		isTarget := v.Version == version
		want := req.Pinned && isTarget
		if v.Pinned == want {
			continue
		}
		// 置顶只改标记，不算内容更新：沿用这个版本原来的写入时间。
		// 老文件没有 updatedAt 时退回它当前展示用的时间，避免置顶顺手把时间刷成现在。
		updatedAt := v.UpdatedAt
		if updatedAt == "" {
			updatedAt = promptVersionTime(*v)
		}
		path, _, err := s.writePromptVersionPinned(req.PromptID, v.Version, v.Title, v.Category, v.Tags, v.Body, v.CreatedAt, updatedAt, want)
		if err != nil {
			return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
		}
		// 文件实际位置与 frontmatter 里的分类不一致时（手工移动过），
		// 写入会落到新路径；旧文件不删就会留两个同 ID 的版本。
		if v.FilePath != "" && filepath.Clean(v.FilePath) != filepath.Clean(path) {
			removePromptVersionFile(v.FilePath)
		}
	}
	return s.promptByID(req.PromptID)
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
	// 返回零值会让前端以为保存成功、却拿不到 ID 与内容。
	return ipc.PromptDTO{}, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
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
	// 数量按磁盘上的文件算 —— 索引可能残留已删除文件的记录，
	// 用它数会把「最后一个真实版本」误判成还能删。
	var diskVersions []promptFile
	if files, scanErr := s.scanPromptFiles(); scanErr == nil {
		diskVersions = files[promptID]
	}
	if len(diskVersions) > 0 {
		if len(diskVersions) <= 1 {
			return out, ipc.NewError(ipc.CodeInvalidArg, "不能删除最后一个版本")
		}
		// 索引里的路径可能已失效，以磁盘上的实际位置为准。
		for _, v := range diskVersions {
			if fmt.Sprintf("v%d", v.Version) == tag {
				filePath = v.FilePath
				break
			}
		}
	}
	// 先删文件再删索引：删文件失败时报错，索引保持原样可重试。
	if err := removePromptVersionFileStrict(filePath); err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "删除提示词文件失败（文件可能被其他程序占用）", err)
	}
	if _, err := s.conn.Exec("DELETE FROM prompt_versions WHERE prompt_id = ? AND tag = ?", promptID, tag); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "删除提示词版本失败", err)
	}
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

// DeletePrompt 删除一条提示词：先删文件，全部成功后再清索引。
//
// 文件是唯一数据源。反过来做（先删索引再删文件）会出现「界面里没了、
// 文件还在」，下次扫描又复活，而且置顶记录已经丢了。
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

	// 先删文件；任何一个删不掉就整体报错，索引保持原样，用户可以直接重试。
	for _, path := range paths {
		if err := removePromptVersionFileStrict(path); err != nil {
			return ipc.Wrap(ipc.CodeIO, "删除提示词文件失败（文件可能被其他程序占用）", err)
		}
	}

	// 置顶记录是独立表，没有外键级联，随提示词一起清掉。
	if _, err := s.conn.Exec("DELETE FROM prompt_pins WHERE prompt_id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理提示词置顶失败", err)
	}
	if _, err := s.conn.Exec("DELETE FROM prompts WHERE id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除提示词失败", err)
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
