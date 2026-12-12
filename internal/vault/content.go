package vault

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const maxSkillMdSize = 4 << 20

// GetSkillContent 读取技能库中的真实 SKILL.md。
func (s *Service) GetSkillContent(skillID string) (ipc.SkillContent, error) {
	var out ipc.SkillContent
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var path string
	if err := s.conn.QueryRow("SELECT path, slug, name, version, content_hash FROM skills WHERE id = ?", skillID).
		Scan(&path, &out.Slug, &out.Name, &out.Version, &out.Hash); err != nil {
		return out, ipc.Wrap(ipc.CodeNotFound, "技能不在技能库", err)
	}
	path = filepath.Clean(path)
	if !within(s.paths.Skills, path) || path == filepath.Clean(s.paths.Skills) {
		return out, ipc.NewError(ipc.CodePermission, "技能路径不在技能库内")
	}
	file := filepath.Join(path, "SKILL.md")
	info, err := os.Stat(file)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "读取 SKILL.md 失败", err)
	}
	if info.Size() > maxSkillMdSize {
		return out, ipc.NewError(ipc.CodeUnsupported, "SKILL.md 超过 4 MB，暂不支持在详情中编辑")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "读取 SKILL.md 失败", err)
	}
	out.SkillID = skillID
	out.Path = file
	out.Content = string(raw)
	return out, nil
}

// SaveSkillContent 原子写入 SKILL.md，并把旧内容存入 snapshots。
func (s *Service) SaveSkillContent(req ipc.SaveSkillContentRequest) (ipc.SkillContent, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.SkillContent{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if len(req.Content) > maxSkillMdSize {
		return ipc.SkillContent{}, ipc.NewError(ipc.CodeInvalidArg, "SKILL.md 超过 4 MB")
	}
	if _, err := fsx.ParseFrontmatter([]byte(req.Content)); err != nil {
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeParse, "SKILL.md frontmatter 不合法", err)
	}
	current, err := s.GetSkillContent(req.SkillID)
	if err != nil {
		return ipc.SkillContent{}, err
	}
	if err := s.snapshotSkill(current); err != nil {
		return ipc.SkillContent{}, err
	}
	if err := fsx.WriteFileAtomic(current.Path, []byte(req.Content), 0o644); err != nil {
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeIO, "写入 SKILL.md 失败", err)
	}
	if _, err := s.ScanSkills(); err != nil {
		return ipc.SkillContent{}, err
	}
	s.audit("skill.edit", req.SkillID, "", "saved SKILL.md")
	return s.GetSkillContent(req.SkillID)
}

func (s *Service) snapshotSkill(current ipc.SkillContent) error {
	root := filepath.Join(s.paths.AppDir, "snapshots", current.Slug)
	dir := filepath.Join(root, time.Now().Format("20060102-150405.000000000"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建技能快照目录失败", err)
	}
	return fsx.WriteFileAtomic(filepath.Join(dir, "SKILL.md"), []byte(current.Content), 0o600)
}

// ListSkillVersions 返回技能的 SKILL.md 快照，按时间倒序。
func (s *Service) ListSkillVersions(skillID string) ([]ipc.SkillVersion, error) {
	var slug string
	if err := s.conn.QueryRow("SELECT slug FROM skills WHERE id = ?", skillID).Scan(&slug); err != nil {
		return nil, ipc.Wrap(ipc.CodeNotFound, "技能不在技能库", err)
	}
	root := filepath.Join(s.paths.AppDir, "snapshots", slug)
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return []ipc.SkillVersion{}, nil
		}
		return nil, ipc.Wrap(ipc.CodeIO, "读取技能快照失败", err)
	}
	out := make([]ipc.SkillVersion, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		file := filepath.Join(root, entry.Name(), "SKILL.md")
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, ipc.SkillVersion{
			ID: entry.Name(), SkillID: skillID, Slug: slug,
			CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
			SizeBytes: info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// snapshotFile 拼出某个版本快照里的 SKILL.md，并校验版本 id 不含路径分隔符。
func (s *Service) snapshotFile(slug, versionID string) (string, error) {
	id := strings.TrimSpace(versionID)
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return "", ipc.NewError(ipc.CodeInvalidArg, "非法快照 id")
	}
	return filepath.Join(s.paths.AppDir, "snapshots", slug, id, "SKILL.md"), nil
}

// GetSkillVersionContent 读某个快照的 SKILL.md 正文。
//
// 回滚会直接覆盖当前文件，所以回滚前必须能先看一眼内容——
// 光有时间戳和大小，用户没法判断该选哪个。
func (s *Service) GetSkillVersionContent(req ipc.SkillVersionContentRequest) (ipc.SkillContent, error) {
	s.beginOp()
	defer s.endOp()
	var slug, name string
	if err := s.conn.QueryRow("SELECT slug, name FROM skills WHERE id = ?", req.SkillID).Scan(&slug, &name); err != nil {
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeNotFound, "技能不在技能库", err)
	}
	file, err := s.snapshotFile(slug, req.VersionID)
	if err != nil {
		return ipc.SkillContent{}, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return ipc.SkillContent{}, ipc.Wrap(ipc.CodeNotFound, "快照不存在或已被清理", err)
		}
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeIO, "读取快照失败", err)
	}
	return ipc.SkillContent{
		SkillID: req.SkillID,
		Slug:    slug,
		Name:    name,
		Path:    file,
		Version: req.VersionID,
		Content: string(raw),
	}, nil
}

// RestoreSkillVersion 用指定快照覆盖当前 SKILL.md；当前版本会再次进入快照。
func (s *Service) RestoreSkillVersion(req ipc.RestoreSkillVersionRequest) (ipc.SkillContent, error) {
	s.beginOp()
	defer s.endOp()
	var slug string
	if err := s.conn.QueryRow("SELECT slug FROM skills WHERE id = ?", req.SkillID).Scan(&slug); err != nil {
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeNotFound, "技能不在技能库", err)
	}
	if _, err := s.snapshotFile(slug, req.VersionID); err != nil {
		return ipc.SkillContent{}, err
	}
	file := filepath.Join(s.paths.AppDir, "snapshots", slug, req.VersionID, "SKILL.md")
	if !within(filepath.Join(s.paths.AppDir, "snapshots", slug), file) {
		return ipc.SkillContent{}, ipc.NewError(ipc.CodePermission, "快照路径越界")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ipc.SkillContent{}, ipc.NewError(ipc.CodeNotFound, "快照不存在")
		}
		return ipc.SkillContent{}, ipc.Wrap(ipc.CodeIO, "读取快照失败", err)
	}
	return s.SaveSkillContent(ipc.SaveSkillContentRequest{SkillID: req.SkillID, Content: string(raw)})
}

// GetSkillNote 返回技能笔记；没有笔记时返回空内容。
func (s *Service) GetSkillNote(skillID string) (ipc.SkillNote, error) {
	out := ipc.SkillNote{SkillID: skillID}
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	err := s.conn.QueryRow("SELECT body, updated_at FROM skill_notes WHERE skill_id = ?", skillID).Scan(&out.Body, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取技能笔记失败", err)
	}
	return out, nil
}

// SaveSkillNote 保存技能笔记。
func (s *Service) SaveSkillNote(req ipc.SaveSkillNoteRequest) (ipc.SkillNote, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.SkillNote{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM skills WHERE id = ?", req.SkillID).Scan(&exists); err != nil || exists == 0 {
		return ipc.SkillNote{}, ipc.NewError(ipc.CodeNotFound, "技能不在技能库")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.conn.Exec(`INSERT INTO skill_notes (skill_id, body, updated_at) VALUES (?, ?, ?)
ON CONFLICT(skill_id) DO UPDATE SET body = excluded.body, updated_at = excluded.updated_at`, req.SkillID, req.Body, now); err != nil {
		return ipc.SkillNote{}, ipc.Wrap(ipc.CodeDB, "保存技能笔记失败", err)
	}
	s.audit("skill.note", req.SkillID, "", "saved note")
	return ipc.SkillNote{SkillID: req.SkillID, Body: req.Body, UpdatedAt: now}, nil
}
