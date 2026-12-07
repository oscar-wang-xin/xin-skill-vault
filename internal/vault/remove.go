package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// RemoveDistribution 从 Agent 目录移除技能链接或副本，并删除关系。
// 只删除记录在案的目标路径；链接只删链接本身，不跟随到技能源目录。
func (s *Service) RemoveDistribution(req ipc.RemoveDistributionRequest) (ipc.RemoveDistributionResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.RemoveDistributionResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if len(req.SkillIDs) == 0 || req.AgentID == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "请选择技能和 Agent")
	}

	var agentPath string
	err := s.conn.QueryRow("SELECT path FROM agents WHERE id = ?", req.AgentID).Scan(&agentPath)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ipc.NewError(ipc.CodeNotFound, "Agent 不在分发记录里")
	}
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取 Agent 失败", err)
	}
	agentRoot, err := s.safeAgentRoot(agentPath)
	if err != nil {
		return result, ipc.NewError(ipc.CodeInvalidArg, err.Error())
	}

	placeholders := make([]string, len(req.SkillIDs))
	args := make([]any, 0, len(req.SkillIDs)+1)
	for i, id := range req.SkillIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, req.AgentID)
	query := fmt.Sprintf(`
SELECT sa.skill_id, sa.target_path, sa.mode, s.path, s.slug
FROM skill_agents sa
JOIN skills s ON s.id = sa.skill_id
WHERE sa.skill_id IN (%s) AND sa.agent_id = ?`, strings.Join(placeholders, ","))

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取分发关系失败", err)
	}
	type link struct {
		skillID, target, mode, source, slug string
	}
	var links []link
	for rows.Next() {
		var item link
		if err := rows.Scan(&item.skillID, &item.target, &item.mode, &item.source, &item.slug); err != nil {
			rows.Close()
			return result, ipc.Wrap(ipc.CodeDB, "解析分发关系失败", err)
		}
		links = append(links, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "遍历分发关系失败", err)
	}

	// 先预检全部目标，避免第二个目标异常时第一个已经被删除。
	for _, item := range links {
		target := filepath.Clean(item.target)
		if err := validateRemovalTarget(agentRoot, s.paths.Skills, s.paths.AppDir, target, item.slug); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			if item.mode == "link" && !fsx.IsLinkTo(target, item.source) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: "目标不是指向技能库的链接，已跳过"})
			} else if item.mode == "copy" {
				if meta, readErr := fsx.ReadSkill(target); readErr != nil || meta.Slug != item.slug {
					result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: "目标副本不完整，已跳过"})
				}
			}
		}
	}
	if len(result.Errors) > 0 {
		return result, nil
	}

	for _, item := range links {
		target := filepath.Clean(item.target)
		if err := validateRemovalTarget(agentRoot, s.paths.Skills, s.paths.AppDir, target, item.slug); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			if item.mode == "link" && fsx.IsLinkTo(target, item.source) {
				if err := os.Remove(target); err != nil {
					result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
					continue
				}
			} else if item.mode == "copy" {
				if err := os.RemoveAll(target); err != nil {
					result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
					continue
				}
			} else {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: "目标不是指向技能库的链接，已跳过"})
				if cfg.BatchAbort {
					break
				}
				continue
			}
		} else if !os.IsNotExist(err) {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}

		if _, err := s.conn.Exec("DELETE FROM skill_agents WHERE skill_id = ? AND agent_id = ?", item.skillID, req.AgentID); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		result.Removed++
	}
	s.audit("remove", strings.Join(req.SkillIDs, ","), req.AgentID, fmt.Sprintf("removed=%d", result.Removed))
	return result, nil
}

func validateRemovalTarget(agentRoot, skillsRoot, appDir, target, slug string) error {
	if target == "" {
		return fmt.Errorf("目标路径为空")
	}
	if filepath.Base(target) != slug {
		return fmt.Errorf("目标目录名与技能 slug 不一致")
	}
	if !within(agentRoot, target) || filepath.Clean(agentRoot) == target {
		return fmt.Errorf("目标不在 Agent 目录内")
	}
	if within(skillsRoot, target) || within(appDir, target) {
		return fmt.Errorf("不能删除技能库或应用数据")
	}
	return nil
}
