package vault

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ScanSkills 扫描技能根目录并把结果写入索引。
// 只读取技能目录，不会创建、删除或改写其中的文件。
func (s *Service) ScanSkills() (ipc.ScanResult, error) {
	s.beginOp()
	defer s.endOp()
	result := ipc.ScanResult{Errors: []ipc.ScanError{}}
	done := trackOp("scan")
	defer func() { done("total", result.Total, "errors", len(result.Errors)) }()
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if !s.paths.SkillsExists() {
		return result, nil
	}

	roots := []struct {
		path     string
		disabled bool
	}{
		{path: s.paths.Skills, disabled: false},
		{path: s.paths.DisabledSkills, disabled: true},
	}
	readDone := trackOp("scan/read")
	// 先收集待读目录，再并发读取：每个目录都要遍历文件算哈希，
	// 串行时这一步占掉九成扫描时间。
	type scanDir struct {
		path     string
		disabled bool
	}
	var scanDirs []scanDir
	for _, root := range roots {
		entries, err := os.ReadDir(root.path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return result, ipc.Wrap(ipc.CodeIO, "读取技能目录失败", err)
		}
		for _, entry := range entries {
			if s.ignoredName(entry.Name()) {
				continue
			}
			if !root.disabled && entry.Name() == ".disabled" {
				continue
			}
			dir := filepath.Join(root.path, entry.Name())
			// Windows junction 的 DirEntry 可能不是目录；用 Readlink 兼容链接目录。
			if !entry.IsDir() {
				if _, err := os.Readlink(dir); err != nil {
					continue
				}
			}
			scanDirs = append(scanDirs, scanDir{path: dir, disabled: root.disabled})
		}
	}
	paths := make([]string, len(scanDirs))
	for i, item := range scanDirs {
		paths[i] = item.path
	}
	reads := fsx.ReadSkills(paths, fsx.ReadSkillWorkers, s.scanCacheLookup())

	metas := make([]fsx.SkillMeta, 0, len(reads))
	seen := make(map[string]bool, len(reads))
	for i, read := range reads {
		if read.Err != nil {
			if errors.Is(read.Err, fsx.ErrNoSkillFile) {
				continue
			}
			// 目录存在但暂时读不了：保留已有索引，避免一次权限抖动丢掉分发关系。
			seen[filepath.Clean(read.Dir)] = true
			result.Errors = append(result.Errors, ipc.ScanError{Path: read.Dir, Message: read.Err.Error()})
			slog.Warn("skip skill during scan", "path", read.Dir, "error", read.Err)
			continue
		}
		meta := read.Meta
		meta.Disabled = scanDirs[i].disabled
		metas = append(metas, meta)
		seen[filepath.Clean(read.Dir)] = true
	}
	// 正常目录优先：同名技能同时存在于 .disabled/ 时，忽略停用副本。
	enabledSlugs := make(map[string]bool, len(metas))
	for _, meta := range metas {
		if !meta.Disabled {
			enabledSlugs[meta.Slug] = true
		}
	}
	filtered := metas[:0]
	for _, meta := range metas {
		if meta.Disabled && enabledSlugs[meta.Slug] {
			result.Errors = append(result.Errors, ipc.ScanError{Path: meta.Path, Message: "同名技能已启用，忽略 .disabled 副本"})
			delete(seen, filepath.Clean(meta.Path))
			continue
		}
		filtered = append(filtered, meta)
	}
	metas = filtered
	result.Total = len(metas)
	readDone("skills", len(metas))

	storeDone := trackOp("scan/store")
	added, updated, removed, err := s.storeScannedSkills(metas, seen)
	storeDone("added", added, "updated", updated)
	if err != nil {
		return result, err
	}
	reconDone := trackOp("scan/recon")
	if err := s.reconcileAgentDistributions(); err != nil {
		return result, err
	}
	reconDone()
	result.Added = added
	result.Updated = updated
	result.Removed = removed
	s.audit("scan", "", "", fmt.Sprintf("total=%d added=%d updated=%d removed=%d", result.Total, added, updated, removed))
	return result, nil
}

// reconcileAgentDistributions 清理目标已被手动删除的分发关系。
// 只处理确定不存在（含断链）的路径；权限等临时错误保留关系，等下次刷新再判断。
func (s *Service) reconcileAgentDistributions() error {
	rows, err := s.conn.Query("SELECT skill_id, agent_id, target_path FROM skill_agents")
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取分发关系失败", err)
	}
	type relation struct {
		skillID string
		agentID string
		target  string
	}
	var stale []relation
	for rows.Next() {
		var item relation
		if err := rows.Scan(&item.skillID, &item.agentID, &item.target); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析分发关系失败", err)
		}
		target := filepath.Clean(s.paths.ExpandPath(item.target))
		if item.target == "" || target == "" {
			stale = append(stale, item)
			continue
		}
		if _, statErr := os.Stat(target); statErr == nil {
			continue
		} else if !errors.Is(statErr, os.ErrNotExist) {
			// 权限等问题不等于失效，不能据此删关系。
			continue
		}
		// 停用会把目标挪到同级 .disabled/ 下；这时原路径不存在，但技能仍然在这个 Agent 里。
		disabledTarget := filepath.Join(filepath.Dir(target), agentDisabledDir, filepath.Base(target))
		if _, disabledErr := os.Stat(disabledTarget); disabledErr == nil {
			continue
		}
		stale = append(stale, item)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭分发关系结果失败", err)
	}
	if err := rows.Err(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "遍历分发关系失败", err)
	}
	for _, item := range stale {
		if _, err := s.conn.Exec("DELETE FROM skill_agents WHERE skill_id = ? AND agent_id = ?", item.skillID, item.agentID); err != nil {
			return ipc.Wrap(ipc.CodeDB, "清理失效分发关系失败", err)
		}
	}
	return nil
}

func (s *Service) ignoredName(name string) bool {
	cfg := s.configSnapshot()
	raw := strings.NewReplacer(",", " ", "，", " ", "\n", " ").Replace(cfg.IgnoreRules)
	for _, pattern := range strings.Fields(raw) {
		if ok, _ := filepath.Match(pattern, name); ok {
			return true
		}
	}
	return false
}

func (s *Service) storeScannedSkills(metas []fsx.SkillMeta, seen map[string]bool) (int, int, int, error) {
	tx, err := s.conn.Begin()
	if err != nil {
		return 0, 0, 0, ipc.Wrap(ipc.CodeDB, "开始扫描事务失败", err)
	}
	defer tx.Rollback()

	existing, err := existingSkills(tx)
	if err != nil {
		return 0, 0, 0, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	added, updated := 0, 0
	for _, meta := range metas {
		id, ok := existing.byPath[meta.Path]
		if !ok {
			if slugID, ok := existing.bySlug[meta.Slug]; ok {
				id = slugID
			} else {
				id = "sk_" + meta.Slug
				for existing.ids[id] {
					id += "_"
				}
			}
		}

		var oldID string
		err := tx.QueryRow("SELECT id FROM skills WHERE path = ? AND id <> ?", meta.Path, id).Scan(&oldID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, 0, ipc.Wrap(ipc.CodeDB, "检查路径冲突失败", err)
		}
		if oldID != "" {
			if _, err := tx.Exec("DELETE FROM skills WHERE id = ?", oldID); err != nil {
				return 0, 0, 0, ipc.Wrap(ipc.CodeDB, "清理旧路径失败", err)
			}
		}

		updatedAt := now
		if !meta.ModTime.IsZero() {
			updatedAt = meta.ModTime.UTC().Format(time.RFC3339)
		}
		requires, _ := json.Marshal(meta.Requires)
		_, err = tx.Exec(`
INSERT INTO skills (id, slug, name, description, version, source, path, enabled,
                    content_hash, dir_fingerprint, size_bytes, file_count, requires, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, 'manual', ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  slug = excluded.slug,
  name = excluded.name,
  description = excluded.description,
  version = excluded.version,
  path = excluded.path,
  enabled = excluded.enabled,
  content_hash = excluded.content_hash,
  dir_fingerprint = excluded.dir_fingerprint,
  size_bytes = excluded.size_bytes,
  file_count = excluded.file_count,
  requires = excluded.requires,
  updated_at = excluded.updated_at`,
			id, meta.Slug, meta.Name, meta.Description, meta.Version, meta.Path,
			boolInt(!meta.Disabled), meta.Hash, meta.Fingerprint, meta.SizeBytes, meta.FileCount,
			string(requires), now, updatedAt,
		)
		if err != nil {
			return 0, 0, 0, ipc.Wrap(ipc.CodeDB, "写入技能索引失败", err)
		}
		if err := syncFrontmatterTags(tx, id, meta.Tags); err != nil {
			return 0, 0, 0, err
		}
		if _, ok := existing.byPath[meta.Path]; ok {
			updated++
		} else {
			added++
		}
	}

	removed, err := deleteMissingSkills(tx, s.paths.Skills, seen)
	if err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, ipc.Wrap(ipc.CodeDB, "提交扫描事务失败", err)
	}
	return added, updated, removed, nil
}

type skillIndex struct {
	ids    map[string]bool
	byPath map[string]string
	bySlug map[string]string
}

// scanCacheLookup 读出上次扫描留下的目录指纹与内容哈希。
//
// 读失败时返回 nil：调用方退回全量哈希，不影响扫描结果，只是慢一点。
func (s *Service) scanCacheLookup() fsx.SkillCacheLookup {
	rows, err := s.conn.Query("SELECT path, COALESCE(content_hash, ''), COALESCE(dir_fingerprint, '') FROM skills")
	if err != nil {
		slog.Warn("read scan cache", "error", err)
		return nil
	}
	defer rows.Close()

	type entry struct{ fingerprint, hash string }
	byPath := make(map[string]entry)
	for rows.Next() {
		var path, hash, fingerprint string
		if err := rows.Scan(&path, &hash, &fingerprint); err != nil {
			slog.Warn("parse scan cache", "error", err)
			return nil
		}
		byPath[filepath.Clean(path)] = entry{fingerprint: fingerprint, hash: hash}
	}
	if err := rows.Err(); err != nil {
		slog.Warn("iterate scan cache", "error", err)
		return nil
	}

	return func(dir string) (string, string) {
		if item, ok := byPath[filepath.Clean(dir)]; ok {
			return item.fingerprint, item.hash
		}
		return "", ""
	}
}

func existingSkills(tx *sql.Tx) (skillIndex, error) {
	index := skillIndex{ids: map[string]bool{}, byPath: map[string]string{}, bySlug: map[string]string{}}
	rows, err := tx.Query("SELECT id, path, slug FROM skills")
	if err != nil {
		return index, ipc.Wrap(ipc.CodeDB, "读取现有技能索引失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, path, slug string
		if err := rows.Scan(&id, &path, &slug); err != nil {
			return index, ipc.Wrap(ipc.CodeDB, "解析现有技能索引失败", err)
		}
		index.ids[id] = true
		index.byPath[path] = id
		index.bySlug[slug] = id
	}
	return index, rows.Err()
}

func deleteMissingSkills(tx *sql.Tx, root string, seen map[string]bool) (int, error) {
	rows, err := tx.Query("SELECT id, path FROM skills")
	if err != nil {
		return 0, ipc.Wrap(ipc.CodeDB, "读取待清理技能失败", err)
	}
	var missing []string
	prefix := filepath.Clean(root) + string(os.PathSeparator)
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			rows.Close()
			return 0, ipc.Wrap(ipc.CodeDB, "解析待清理技能失败", err)
		}
		if strings.HasPrefix(filepath.Clean(path)+string(os.PathSeparator), prefix) && !seen[filepath.Clean(path)] {
			missing = append(missing, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, id := range missing {
		if _, err := tx.Exec("DELETE FROM skills WHERE id = ?", id); err != nil {
			return 0, ipc.Wrap(ipc.CodeDB, fmt.Sprintf("删除缺失技能 %s 失败", id), err)
		}
	}
	return len(missing), nil
}

// syncFrontmatterTags 只替换来自 SKILL.md 的标签，保留用户手动标签。
func syncFrontmatterTags(tx *sql.Tx, skillID string, raw []string) error {
	if _, err := tx.Exec("DELETE FROM skill_tags WHERE skill_id = ? AND source = 'frontmatter'", skillID); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理旧 frontmatter 标签失败", err)
	}
	seen := map[string]bool{}
	for _, value := range raw {
		tag := strings.TrimSpace(value)
		if tag == "" || len([]rune(tag)) > 32 || strings.ContainsAny(tag, ",\n\r") || seen[tag] {
			continue
		}
		seen[tag] = true
		if _, err := tx.Exec("INSERT INTO skill_tags(skill_id, tag, source) VALUES (?, ?, 'frontmatter') ON CONFLICT(skill_id, tag) DO NOTHING", skillID, tag); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入 frontmatter 标签失败", err)
		}
	}
	return nil
}
