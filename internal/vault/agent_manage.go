package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const agentDisabledDir = ".disabled"

// SetAgentSkillEnabled 只修改指定 Agent 目录中的技能状态。
// 禁用时把技能移入 <agent>/.disabled/，不触碰技能库或其他 Agent。
func (s *Service) SetAgentSkillEnabled(req ipc.AgentSkillToggleRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	active := filepath.Join(root, slug)
	disabledRoot := filepath.Join(root, agentDisabledDir)
	disabled := filepath.Join(disabledRoot, slug)

	if req.Enabled {
		if _, err := os.Lstat(disabled); err != nil {
			return ipc.NewError(ipc.CodeNotFound, "Agent 中没有已禁用的技能："+slug)
		}
		if _, err := os.Lstat(active); err == nil {
			return ipc.NewError(ipc.CodeConflict, "Agent 目录中已有同名技能："+slug)
		}
		if err := moveDir(disabled, active); err != nil {
			return ipc.Wrap(ipc.CodeIO, "启用 Agent 技能失败", err)
		}
		if err := s.restoreAgentDistribution(req, slug, active); err != nil {
			return err
		}
		return nil
	}

	if _, err := os.Lstat(active); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个技能："+slug)
	}
	if err := os.MkdirAll(disabledRoot, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建 Agent 禁用目录失败", err)
	}
	// 同一个技能只保留最后一次禁用副本。
	if _, err := os.Lstat(disabled); err == nil {
		if err := removeAgentSkillPath(disabled); err != nil {
			return ipc.Wrap(ipc.CodeIO, "覆盖旧禁用副本失败", err)
		}
	}
	if err := moveDir(active, disabled); err != nil {
		return ipc.Wrap(ipc.CodeIO, "禁用 Agent 技能失败", err)
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return err
	}
	s.audit("agent.skill_disable", "sk_"+slug, req.AgentID, "disabled="+slug)
	return nil
}

// DeleteAgentSkill 删除指定 Agent 目录中的链接或副本，技能库源目录保持不动。
func (s *Service) DeleteAgentSkill(req ipc.AgentSkillDeleteRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个技能："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除 Agent 技能失败", err)
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return err
	}
	s.audit("agent.skill_delete", "sk_"+slug, req.AgentID, "deleted="+slug)
	return nil
}

// LinkAgentSkill 删除 Agent 本地副本，改为指向技能库同名 Skill 的链接。
func (s *Service) LinkAgentSkill(req ipc.AgentSkillLinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	var skillID, vaultPath string
	err = s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill："+slug)
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", err)
	}
	if _, err := os.Stat(vaultPath); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if fsx.IsLinkTo(target, vaultPath) {
		return ipc.NewError(ipc.CodeConflict, "该技能已经关联技能库："+slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个技能："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除 Agent 本地副本失败", err)
	}
	linkMode := s.configSnapshot().LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	if err := fsx.LinkDir(vaultPath, target, linkMode); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建技能库链接失败", err)
	}
	if !req.Disabled {
		if err := s.recordDistribution(skillID, ipc.DistributeTarget{
			ID:   req.AgentID,
			Name: req.AgentName,
			Path: req.AgentPath,
		}, target, "link"); err != nil {
			return err
		}
	}
	s.audit("agent.skill_link", "sk_"+slug, req.AgentID, "target="+vaultPath)
	return nil
}

// UnlinkAgentSkill 解除 Agent 技能与技能库的链接。
// mode=delete 直接删除链接；mode=copy 把技能库内容复制成 Agent 本地副本。
func (s *Service) UnlinkAgentSkill(req ipc.AgentSkillUnlinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个技能："+slug)
	}
	if _, err := os.Readlink(target); err != nil {
		return ipc.NewError(ipc.CodeInvalidArg, "目标不是链接："+slug)
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "delete" && mode != "copy" {
		return ipc.NewError(ipc.CodeInvalidArg, "未知解除链接方式")
	}

	var skillID, vaultPath string
	err = s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", err)
	}
	if mode == "copy" {
		if errors.Is(err, sql.ErrNoRows) || vaultPath == "" {
			return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill，无法复制："+slug)
		}
		if _, statErr := os.Stat(vaultPath); statErr != nil {
			return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
		}
		tmp := target + fmt.Sprintf(".unlink-%d", time.Now().UnixNano())
		if err := fsx.CopyDir(vaultPath, tmp); err != nil {
			_ = os.RemoveAll(tmp)
			return ipc.Wrap(ipc.CodeIO, "复制技能到 Agent 目录失败", err)
		}
		if err := removeAgentSkillPath(target); err != nil {
			_ = os.RemoveAll(tmp)
			return ipc.Wrap(ipc.CodeIO, "删除技能库链接失败", err)
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.RemoveAll(tmp)
			return ipc.Wrap(ipc.CodeIO, "替换 Agent 本地副本失败", err)
		}
	} else {
		if err := removeAgentSkillPath(target); err != nil {
			return ipc.Wrap(ipc.CodeIO, "删除技能库链接失败", err)
		}
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return err
	}
	s.audit("agent.skill_unlink", "sk_"+slug, req.AgentID, "mode="+mode)
	return nil
}

// RepairAgentLink 只修复目标目录已不存在的 Agent 链接。
// 技能库存在同名 Skill 时重新指向它；不存在时由调用方决定是否删除。
func (s *Service) RepairAgentLink(req ipc.AgentSkillRepairLinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个链接："+slug)
	}
	linkTarget, err := os.Readlink(target)
	if err != nil {
		return ipc.NewError(ipc.CodeInvalidArg, "目标不是链接："+slug)
	}
	if !linkTargetMissing(target, linkTarget) {
		return ipc.NewError(ipc.CodeConflict, "链接目标仍然存在，不是无效链接："+slug)
	}

	var skillID, vaultPath string
	err = s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill："+slug)
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", err)
	}
	if _, err := os.Stat(vaultPath); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除无效链接失败", err)
	}
	linkMode := s.configSnapshot().LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	if err := fsx.LinkDir(vaultPath, target, linkMode); err != nil {
		return ipc.Wrap(ipc.CodeIO, "重新创建技能库链接失败", err)
	}
	if !req.Disabled {
		if err := s.recordDistribution(skillID, ipc.DistributeTarget{
			ID:   req.AgentID,
			Name: req.AgentName,
			Path: req.AgentPath,
		}, target, "link"); err != nil {
			return err
		}
	}
	s.audit("agent.link_repair", "sk_"+slug, req.AgentID, "target="+vaultPath)
	return nil
}

func (s *Service) agentSkillRoot(raw string) (string, error) {
	root, err := s.safeAgentRoot(raw)
	if err != nil {
		code := ipc.CodeInvalidArg
		if errors.Is(err, os.ErrNotExist) {
			code = ipc.CodeNotFound
		}
		return "", ipc.NewError(code, err.Error())
	}
	return root, nil
}

func cleanAgentSkillSlug(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	if slug == "" || slug == "." || slug == ".." || filepath.Base(slug) != slug || strings.ContainsAny(slug, `/\\`) {
		return "", ipc.NewError(ipc.CodeInvalidArg, "非法技能 slug")
	}
	return slug, nil
}

func (s *Service) deleteAgentSkillRelation(agentID, slug string) error {
	if strings.TrimSpace(agentID) == "" {
		return nil
	}
	if _, err := s.conn.Exec(
		"DELETE FROM skill_agents WHERE agent_id = ? AND skill_id IN (SELECT id FROM skills WHERE slug = ?)",
		agentID, slug,
	); err != nil {
		return ipc.Wrap(ipc.CodeDB, "更新 Agent 分发关系失败", err)
	}
	return nil
}

func (s *Service) restoreAgentDistribution(req ipc.AgentSkillToggleRequest, slug, path string) error {
	var skillID string
	err := s.conn.QueryRow("SELECT id FROM skills WHERE slug = ?", slug).Scan(&skillID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能索引失败", err)
	}
	mode := "copy"
	if isLinkPath(path) {
		mode = "link"
	}
	target := ipc.DistributeTarget{
		ID:   req.AgentID,
		Name: req.AgentName,
		Path: req.AgentPath,
	}
	return s.recordDistribution(skillID, target, path, mode)
}

func isLinkPath(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// removeAgentSkillPath 只删链接本身或目录副本，不跟随到技能库源目录。
func removeAgentSkillPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(path)
	}
	return os.RemoveAll(path)
}
