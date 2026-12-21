package vault

import (
	"database/sql"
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

// SetSkillEnabled 启停技能；停用会把目录移到 ~/.xin/skills/.disabled/。
func (s *Service) SetSkillEnabled(req ipc.SetSkillEnabledRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if strings.TrimSpace(req.SkillID) == "" {
		return ipc.NewError(ipc.CodeInvalidArg, "缺少技能 ID")
	}
	var slug, path string
	var currentlyEnabled int
	err := s.conn.QueryRow("SELECT slug, path, enabled FROM skills WHERE id = ?", req.SkillID).
		Scan(&slug, &path, &currentlyEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "技能不存在")
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	path = filepath.Clean(path)
	if !within(s.paths.Skills, path) || path == filepath.Clean(s.paths.Skills) {
		return ipc.NewError(ipc.CodePermission, "技能路径不在技能库内")
	}
	targetRoot := s.paths.Skills
	if !req.Enabled {
		targetRoot = s.paths.DisabledSkills
	}
	targetRoot = filepath.Clean(targetRoot)
	dest := filepath.Join(targetRoot, slug)
	if path == dest {
		return s.updateEnabled(req.SkillID, req.Enabled)
	}
	destExists := false
	if _, err := os.Lstat(dest); err == nil {
		if req.Enabled {
			return ipc.NewError(ipc.CodeConflict, "目标位置已存在同名技能："+slug)
		}
		destExists = true
	} else if !os.IsNotExist(err) {
		return ipc.Wrap(ipc.CodeIO, "检查目标位置失败", err)
	}
	if !req.Enabled {
		if err := s.removeSkillDistributions(req.SkillID); err != nil {
			return err
		}
		// 同一技能再次停用时只保留最后一次副本，直接覆盖旧的 .disabled 目录。
		if destExists {
			if err := removeAgentSkillPath(dest); err != nil {
				return ipc.Wrap(ipc.CodeIO, "覆盖旧停用副本失败", err)
			}
		}
	}
	if err := os.MkdirAll(targetRoot, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建技能状态目录失败", err)
	}
	if err := moveDir(path, dest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "移动技能目录失败", err)
	}
	now := time.Now()
	if !req.Enabled {
		// 回收站用目录 mtime 作为最后一次禁用时间；一个技能只保留一个条目。
		if err := os.Chtimes(dest, now, now); err != nil {
			slog.Warn("touch disabled skill failed", "path", dest, "error", err)
		}
	}
	if _, err := s.conn.Exec("UPDATE skills SET path = ?, enabled = ?, updated_at = ? WHERE id = ?",
		dest, boolInt(req.Enabled), now.UTC().Format(time.RFC3339), req.SkillID); err != nil {
		// 移动已完成但索引更新失败：尽力移回原处。
		if rollbackErr := moveDir(dest, path); rollbackErr != nil {
			return ipc.Wrap(ipc.CodeDB, "更新技能状态失败，目录也已移动", err)
		}
		return ipc.Wrap(ipc.CodeDB, "更新技能状态失败", err)
	}
	s.audit("skill.enabled", req.SkillID, "", fmt.Sprintf("enabled=%t path=%s", req.Enabled, dest))
	return nil
}

func (s *Service) updateEnabled(skillID string, enabled bool) error {
	res, err := s.conn.Exec("UPDATE skills SET enabled = ?, updated_at = ? WHERE id = ?",
		boolInt(enabled), time.Now().UTC().Format(time.RFC3339), skillID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "更新技能状态失败", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ipc.NewError(ipc.CodeNotFound, "技能不存在")
	}
	s.audit("skill.enabled", skillID, "", fmt.Sprintf("enabled=%t", enabled))
	return nil
}

// removeSkillDistributions 在停用/删除前解除 Agent 与项目分发。
func (s *Service) removeSkillDistributions(skillID string) error {
	return s.detachSkillDistributions(skillID)
}

// SetSkillTags 替换技能标签；标签会去重并做长度/数量限制。
func (s *Service) SetSkillTags(req ipc.SetSkillTagsRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if strings.TrimSpace(req.SkillID) == "" {
		return ipc.NewError(ipc.CodeInvalidArg, "缺少技能 ID")
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM skills WHERE id = ?", req.SkillID).Scan(&exists); err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	if exists == 0 {
		return ipc.NewError(ipc.CodeNotFound, "技能不存在")
	}
	tags := make([]string, 0, len(req.Tags))
	seen := map[string]bool{}
	for _, raw := range req.Tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > 32 || strings.ContainsAny(tag, ",\n\r") {
			return ipc.NewError(ipc.CodeInvalidArg, "标签不能包含逗号或换行，且最长 32 字")
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	if len(tags) > 20 {
		return ipc.NewError(ipc.CodeInvalidArg, "一个技能最多 20 个标签")
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始标签事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM skill_tags WHERE skill_id = ?", req.SkillID); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理技能标签失败", err)
	}
	for _, tag := range tags {
		if _, err := tx.Exec("INSERT INTO skill_tags(skill_id, tag, source) VALUES (?, ?, 'manual')", req.SkillID, tag); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入技能标签失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "提交技能标签失败", err)
	}
	s.audit("skill.tags", req.SkillID, "", fmt.Sprintf("tags=%s", strings.Join(tags, ",")))
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// SetSkillsEnabled 批量启停；单条失败时保留错误并继续（BatchAbort 开启时中断）。
func (s *Service) SetSkillsEnabled(req ipc.SetSkillsEnabledRequest) (ipc.UninstallResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.UninstallResult{Errors: []ipc.ScanError{}}
	if len(req.SkillIDs) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "没有选择技能")
	}
	for _, id := range req.SkillIDs {
		if err := s.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: id, Enabled: req.Enabled}); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: id, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		result.Removed++
	}
	return result, nil
}

// DeleteSkills 批量删除；单条失败时保留错误并继续（BatchAbort 开启时中断）。
func (s *Service) DeleteSkills(req ipc.DeleteSkillsRequest) (ipc.UninstallResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.UninstallResult{Errors: []ipc.ScanError{}}
	if len(req.SkillIDs) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "没有选择技能")
	}
	for _, id := range req.SkillIDs {
		removed, err := s.deleteSkill(id, "delete")
		result.Removed += removed.Removed
		result.Errors = append(result.Errors, removed.Errors...)
		result.RemovedLinks = append(result.RemovedLinks, removed.RemovedLinks...)
		if err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: id, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		if removed.Removed == 0 {
			result.Errors = append(result.Errors, ipc.ScanError{Path: id, Message: "删除未完成"})
			if cfg.BatchAbort {
				break
			}
		}
	}
	return result, nil
}

// preflightSkillDistributions 在实际删除前验证所有目标，避免先删掉一半再失败。
func (s *Service) preflightSkillDistributions(skillID string) error {
	rows, err := s.conn.Query(`SELECT sa.target_path, sa.mode, COALESCE(a.path,''), s.path, s.slug
FROM skill_agents sa JOIN skills s ON s.id = sa.skill_id
LEFT JOIN agents a ON a.id = sa.agent_id WHERE sa.skill_id = ?`, skillID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "预检 Agent 分发失败", err)
	}
	type item struct{ target, mode, agentPath, source, slug string }
	var agents []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.target, &it.mode, &it.agentPath, &it.source, &it.slug); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "预检 Agent 分发失败", err)
		}
		agents = append(agents, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历 Agent 分发预检失败", err)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭 Agent 分发预检失败", err)
	}
	for _, it := range agents {
		target := filepath.Clean(it.target)
		if err := validateRemovalTarget(s.paths.ExpandPath(it.agentPath), s.paths.Skills, s.paths.AppDir, target, it.slug); err != nil {
			return ipc.Wrap(ipc.CodePermission, "分发目标不安全："+target, err)
		}
		if _, err := os.Lstat(target); err == nil {
			if it.mode == "link" && !fsx.IsLinkTo(target, filepath.Clean(it.source)) {
				return ipc.NewError(ipc.CodeConflict, "目标已不是指向技能库的链接："+target)
			}
			if it.mode == "copy" {
				if meta, readErr := fsx.ReadSkill(target); readErr != nil || meta.Slug != it.slug {
					return ipc.NewError(ipc.CodeConflict, "目标副本不完整，停止解除分发："+target)
				}
			}
		} else if !os.IsNotExist(err) {
			return ipc.Wrap(ipc.CodeIO, "预检分发目标失败", err)
		}
	}

	rows, err = s.conn.Query(`SELECT pd.target_path, pd.mode, p.path, s.path, s.slug
FROM project_distributions pd JOIN projects p ON p.id = pd.project_id
JOIN skills s ON s.id = pd.skill_id WHERE pd.skill_id = ?`, skillID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "预检项目分发失败", err)
	}
	type projectItem struct{ target, mode, projectPath, source, slug string }
	var projects []projectItem
	for rows.Next() {
		var it projectItem
		if err := rows.Scan(&it.target, &it.mode, &it.projectPath, &it.source, &it.slug); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "预检项目分发失败", err)
		}
		projects = append(projects, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目分发预检失败", err)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目分发预检失败", err)
	}
	for _, it := range projects {
		target := filepath.Clean(it.target)
		if err := validateRemovalTarget(it.projectPath, s.paths.Skills, s.paths.AppDir, target, it.slug); err != nil {
			return ipc.Wrap(ipc.CodePermission, "项目分发目标不安全："+target, err)
		}
		if _, err := os.Lstat(target); err == nil {
			if it.mode == "link" && !fsx.IsLinkTo(target, filepath.Clean(it.source)) {
				return ipc.NewError(ipc.CodeConflict, "项目目标是普通目录或指向别处："+target)
			}
			if it.mode == "copy" {
				if meta, readErr := fsx.ReadSkill(target); readErr != nil || meta.Slug != it.slug {
					return ipc.NewError(ipc.CodeConflict, "项目副本不完整，停止解除分发："+target)
				}
			}
		} else if !os.IsNotExist(err) {
			return ipc.Wrap(ipc.CodeIO, "预检项目分发目标失败", err)
		}
	}
	return nil
}

// SetSkillFavorite 收藏或取消收藏一个技能；收藏只是索引数据，不碰技能目录。
func (s *Service) SetSkillFavorite(req ipc.SetSkillFavoriteRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if strings.TrimSpace(req.SkillID) == "" {
		return ipc.NewError(ipc.CodeInvalidArg, "缺少技能 ID")
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM skills WHERE id = ?", req.SkillID).Scan(&exists); err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	if exists == 0 {
		return ipc.NewError(ipc.CodeNotFound, "技能不存在")
	}
	if req.Favorite {
		_, err := s.conn.Exec(
			"INSERT INTO skill_favorites(skill_id, created_at) VALUES (?, ?) ON CONFLICT(skill_id) DO NOTHING",
			req.SkillID, time.Now().UTC().Format(time.RFC3339),
		)
		if err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入收藏失败", err)
		}
	} else if _, err := s.conn.Exec("DELETE FROM skill_favorites WHERE skill_id = ?", req.SkillID); err != nil {
		return ipc.Wrap(ipc.CodeDB, "取消收藏失败", err)
	}
	s.audit("skill.favorite", req.SkillID, "", fmt.Sprintf("favorite=%t", req.Favorite))
	return nil
}
