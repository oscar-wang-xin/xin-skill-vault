package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ListDistributionModes 返回一个 Agent 下已分发技能的真实模式。
func (s *Service) ListDistributionModes(agentID string) ([]ipc.DistributionModeDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if agentID == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "缺少 Agent ID")
	}
	rows, err := s.conn.Query(`SELECT skill_id, agent_id, mode, target_path
FROM skill_agents WHERE agent_id = ? ORDER BY skill_id`, agentID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取分发模式失败", err)
	}
	defer rows.Close()
	out := make([]ipc.DistributionModeDTO, 0)
	for rows.Next() {
		var item ipc.DistributionModeDTO
		if err := rows.Scan(&item.SkillID, &item.AgentID, &item.Mode, &item.TargetPath); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析分发模式失败", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SetDistributionMode 真正把目标重建为 link/copy，再更新关系表。
func (s *Service) SetDistributionMode(req ipc.SetDistributionModeRequest) (ipc.DistributionModeDTO, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.DistributionModeDTO{SkillID: req.SkillID, AgentID: req.AgentID, Mode: req.Mode}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.SkillID == "" || req.AgentID == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "缺少技能或 Agent")
	}
	mode := req.Mode
	if mode != "link" && mode != "copy" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "未知的分发模式："+mode)
	}

	var currentMode, targetPath, source, slug, agentPath string
	err := s.conn.QueryRow(`
SELECT sa.mode, sa.target_path, s.path, s.slug, COALESCE(a.path, '')
FROM skill_agents sa
JOIN skills s ON s.id = sa.skill_id
LEFT JOIN agents a ON a.id = sa.agent_id
WHERE sa.skill_id = ? AND sa.agent_id = ?`, req.SkillID, req.AgentID).
		Scan(&currentMode, &targetPath, &source, &slug, &agentPath)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ipc.NewError(ipc.CodeNotFound, "分发关系不存在")
	}
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取分发关系失败", err)
	}
	if agentPath == "" {
		return result, ipc.NewError(ipc.CodeNotFound, "Agent 目录不存在")
	}
	source = filepath.Clean(source)
	if !within(s.paths.Skills, source) || source == filepath.Clean(s.paths.Skills) {
		return result, ipc.NewError(ipc.CodePermission, "技能源路径不在技能库内")
	}
	target := filepath.Clean(targetPath)
	agentRoot := s.paths.ExpandPath(agentPath)
	if err := validateRemovalTarget(agentRoot, s.paths.Skills, s.paths.AppDir, target, slug); err != nil {
		return result, ipc.Wrap(ipc.CodePermission, "分发目标不安全", err)
	}

	// 已经是目标模式且目标仍然有效时，不重复写盘。
	if currentMode == mode {
		valid := false
		if mode == "link" {
			valid = fsx.IsLinkTo(target, source)
		} else if targetMeta, readErr := fsx.ReadSkill(target); readErr == nil {
			if sourceMeta, srcErr := fsx.ReadSkill(source); srcErr == nil {
				valid = targetMeta.Hash == sourceMeta.Hash
			}
		}
		if valid {
			result.TargetPath = target
			return result, nil
		}
	}

	linkMode := cfg.LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	backup := ""
	if _, statErr := os.Lstat(target); statErr == nil {
		backup, err = s.backupTarget(target, slug)
		if err != nil {
			return result, ipc.Wrap(ipc.CodeIO, "备份旧分发失败", err)
		}
	} else if !os.IsNotExist(statErr) {
		return result, ipc.Wrap(ipc.CodeIO, "检查旧分发失败", statErr)
	}

	restore := func() {
		// 目标可能是刚刚建立的链接；只摘挂载点，避免穿透到技能库。
		_ = removeAgentSkillPath(target)
		if backup != "" {
			_ = moveDir(backup, target)
		}
	}
	actualMode, err := createDistribution(source, target, mode, linkMode)
	if err != nil {
		restore()
		return result, ipc.Wrap(ipc.CodeIO, "切换分发模式失败", err)
	}
	// 切换后同样要确认磁盘上真的换成了预期形态，否则关系会指向一个不存在的目录。
	if err := verifyDistribution(target, source, actualMode); err != nil {
		restore()
		return result, ipc.Wrap(ipc.CodeIO, "切换后的分发不可用", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.conn.Exec("UPDATE skill_agents SET mode = ?, target_path = ?, installed_at = ? WHERE skill_id = ? AND agent_id = ?",
		actualMode, target, now, req.SkillID, req.AgentID); err != nil {
		restore()
		return result, ipc.Wrap(ipc.CodeDB, "保存分发模式失败", err)
	}
	s.audit("skill.mode", req.SkillID, req.AgentID, "mode="+actualMode)
	result.Mode = actualMode
	result.TargetPath = target
	return result, nil
}

// backupTarget 把旧目标移入回收站并返回路径。
func (s *Service) backupTarget(path, slug string) (string, error) {
	dst := filepath.Join(s.paths.AppDir, "trash", fmt.Sprintf("%s-%d", slug, time.Now().UnixNano()))
	if err := moveDir(path, dst); err != nil {
		return "", err
	}
	return dst, nil
}
