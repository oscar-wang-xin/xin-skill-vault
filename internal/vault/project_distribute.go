package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// DistributeProject 把技能写入项目内每个 Agent 的技能目录，并记录项目级关系。
func (s *Service) DistributeProject(req ipc.ProjectDistributeRequest) (ipc.DistributeResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.DistributeResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.ProjectID == "" || len(req.SkillIDs) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "请选择项目和技能")
	}
	var projectPath string
	if err := s.conn.QueryRow("SELECT path FROM projects WHERE id = ?", req.ProjectID).Scan(&projectPath); errors.Is(err, sql.ErrNoRows) {
		return result, ipc.NewError(ipc.CodeNotFound, "项目不存在")
	} else if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	agents, err := s.projectAgents(req.ProjectID)
	if err != nil {
		return result, err
	}
	if len(agents) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "项目还没有配置 Agent")
	}

	mode := req.Mode
	if mode != "copy" {
		mode = "link"
	}
	modeFor := func(skillID string) string {
		if req.Modes != nil && req.Modes[skillID] == "copy" {
			return "copy"
		}
		return mode
	}
	linkMode := cfg.LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}

outer:
	for _, skillID := range req.SkillIDs {
		skillMode := modeFor(skillID)
		var source, slug string
		var enabled int
		err := s.conn.QueryRow("SELECT path, slug, enabled FROM skills WHERE id = ?", skillID).Scan(&source, &slug, &enabled)
		if errors.Is(err, sql.ErrNoRows) {
			result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: "技能不在技能库"})
			if cfg.BatchAbort {
				break outer
			}
			continue
		}
		if err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
		}
		if enabled == 0 {
			result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: "技能已停用，先启用再分发"})
			if cfg.BatchAbort {
				break outer
			}
			continue
		}
		source = filepath.Clean(source)
		if !within(s.paths.Skills, source) || source == filepath.Clean(s.paths.Skills) {
			result.Errors = append(result.Errors, ipc.ScanError{Path: source, Message: "技能路径不在技能库内"})
			continue
		}

		targetAgents := agents
		if assigned, err := s.projectSkillAgents(req.ProjectID, skillID); err != nil {
			return result, err
		} else if len(assigned) > 0 {
			allowed := make(map[string]bool, len(agents))
			for _, id := range agents {
				allowed[id] = true
			}
			targetAgents = make([]string, 0, len(assigned))
			for _, id := range assigned {
				if allowed[id] {
					targetAgents = append(targetAgents, id)
				}
			}
			if len(targetAgents) == 0 {
				result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: "技能没有可分发的项目 Agent"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
		}
		for _, agentID := range targetAgents {
			root, err := projectAgentSkillRoot(projectPath, agentID)
			if err != nil {
				result.Errors = append(result.Errors, ipc.ScanError{Path: agentID, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			dest := filepath.Join(root, slug)
			if _, err := os.Lstat(dest); err == nil {
				if skillMode == "link" && fsx.IsLinkTo(dest, source) {
					result.Skipped++
					if err := s.recordProjectDistribution(req.ProjectID, skillID, agentID, dest, "link"); err != nil {
						result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
						if cfg.BatchAbort {
							break outer
						}
					}
					continue
				}
				switch cfg.ConflictBehavior {
				case "skip":
					result.Skipped++
					continue
				case "overwrite":
					if err := s.backupExisting(dest, filepath.Base(dest)); err != nil {
						result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
						continue
					}
				default:
					result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: "目标已存在"})
					if cfg.BatchAbort {
						break outer
					}
					continue
				}
			} else if !os.IsNotExist(err) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			actualMode, err := createDistribution(source, dest, skillMode, linkMode)
			if err != nil {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			// 与 Agent 分发一致：写完之后必须能在磁盘上真实看到，再记录关系。
			if err := verifyDistribution(dest, source, actualMode); err != nil {
				_ = removeAgentSkillPath(dest)
				result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			if err := s.recordProjectDistribution(req.ProjectID, skillID, agentID, dest, actualMode); err != nil {
				if fsx.IsLinkTo(dest, source) {
					_ = os.Remove(dest)
				} else {
					_ = os.RemoveAll(dest)
				}
				result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			result.Distributed++
			if skillMode == "link" && actualMode == "copy" {
				result.Fallback++
			}
		}
	}
	s.audit("project.distribute", "", "", fmt.Sprintf("project=%s skills=%d distributed=%d skipped=%d fallback=%d", req.ProjectID, len(req.SkillIDs), result.Distributed, result.Skipped, result.Fallback))
	return result, nil
}

// RemoveProjectDistribution 移除项目技能在项目 Agent 目录里的安装件。
func (s *Service) RemoveProjectDistribution(req ipc.ProjectRemoveRequest) (ipc.RemoveDistributionResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.RemoveDistributionResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.ProjectID == "" || len(req.SkillIDs) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "请选择项目和技能")
	}
	var projectPath string
	if err := s.conn.QueryRow("SELECT path FROM projects WHERE id = ?", req.ProjectID).Scan(&projectPath); errors.Is(err, sql.ErrNoRows) {
		return result, ipc.NewError(ipc.CodeNotFound, "项目不存在")
	} else if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}

	placeholders := make([]string, len(req.SkillIDs))
	args := make([]any, 0, len(req.SkillIDs)+1)
	for i, id := range req.SkillIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, req.ProjectID)
	agentFilter := ""
	if req.AgentID != "" {
		agentFilter = " AND pd.agent_id = ?"
		args = append(args, req.AgentID)
	}
	rows, err := s.conn.Query(fmt.Sprintf(`
SELECT pd.skill_id, pd.agent_id, pd.target_path, pd.mode, s.slug, s.path
FROM project_distributions pd
JOIN skills s ON s.id = pd.skill_id
WHERE pd.skill_id IN (%s) AND pd.project_id = ?%s`, strings.Join(placeholders, ","), agentFilter), args...)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取项目分发失败", err)
	}
	type item struct{ skillID, agentID, target, mode, slug, source string }
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.skillID, &it.agentID, &it.target, &it.mode, &it.slug, &it.source); err != nil {
			rows.Close()
			return result, ipc.Wrap(ipc.CodeDB, "解析项目分发失败", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return result, ipc.Wrap(ipc.CodeDB, "遍历项目分发失败", err)
	}
	rows.Close()

	// 先预检全部目标，避免第一个删掉后第二个才报错。
	for _, it := range items {
		target := filepath.Clean(it.target)
		if err := validateRemovalTarget(projectPath, s.paths.Skills, s.paths.AppDir, target, it.slug); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			if it.mode == "link" && !fsx.IsLinkTo(target, it.source) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: "项目目标不是指向技能库的链接，已跳过"})
			} else if it.mode == "copy" {
				if meta, readErr := fsx.ReadSkill(target); readErr != nil || meta.Slug != it.slug {
					result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: "项目副本不完整，已跳过"})
				}
			}
		}
	}
	if len(result.Errors) > 0 {
		return result, nil
	}

	undoRoot := filepath.Join(s.paths.AppDir, "cache", "undo", "project-"+fmt.Sprint(time.Now().UnixNano()))
	type removal struct {
		target string
		backup string
		source string
		link   bool
	}
	var removals []removal
	restore := func() {
		for i := len(removals) - 1; i >= 0; i-- {
			r := removals[i]
			if r.backup != "" {
				_ = moveDir(r.backup, r.target)
			} else if r.link {
				_ = fsx.LinkDir(r.source, r.target, cfg.LinkMode)
			}
		}
		_ = os.RemoveAll(undoRoot)
	}
	for i, it := range items {
		target := filepath.Clean(it.target)
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			restore()
			return result, nil
		}
		if it.mode == "link" {
			if err := os.Remove(target); err != nil {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
				restore()
				return result, nil
			}
			removals = append(removals, removal{target: target, source: it.source, link: true})
			continue
		}
		if err := os.MkdirAll(undoRoot, 0o700); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			restore()
			return result, nil
		}
		backup := filepath.Join(undoRoot, fmt.Sprintf("%d-%s", i, it.slug))
		if err := moveDir(target, backup); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			restore()
			return result, nil
		}
		removals = append(removals, removal{target: target, backup: backup})
	}

	tx, err := s.conn.Begin()
	if err != nil {
		restore()
		return result, ipc.Wrap(ipc.CodeDB, "开始移除事务失败", err)
	}
	for _, it := range items {
		if _, err := tx.Exec("DELETE FROM project_distributions WHERE project_id = ? AND skill_id = ? AND agent_id = ?", req.ProjectID, it.skillID, it.agentID); err != nil {
			_ = tx.Rollback()
			restore()
			return result, ipc.Wrap(ipc.CodeDB, "移除项目分发失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		restore()
		return result, ipc.Wrap(ipc.CodeDB, "提交项目分发移除失败", err)
	}
	_ = os.RemoveAll(undoRoot)
	result.Removed = len(items)
	s.audit("project.remove", "", "", fmt.Sprintf("project=%s skills=%d removed=%d", req.ProjectID, len(req.SkillIDs), result.Removed))
	return result, nil
}

func (s *Service) projectAgents(projectID string) ([]string, error) {
	rows, err := s.conn.Query("SELECT agent_id FROM project_agents WHERE project_id = ?", projectID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目 Agent 失败", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析项目 Agent 失败", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) recordProjectDistribution(projectID, skillID, agentID, target, mode string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.conn.Exec(`
INSERT INTO project_distributions (project_id, skill_id, agent_id, target_path, mode, installed_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(project_id, skill_id, agent_id) DO UPDATE SET
  target_path = excluded.target_path, mode = excluded.mode, installed_at = excluded.installed_at`,
		projectID, skillID, agentID, target, mode, now)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "记录项目分发失败", err)
	}
	return nil
}

func projectAgentSkillRoot(projectPath, agentID string) (string, error) {
	sub, ok := agents.ProjectDir(agentID)
	if !ok {
		return "", ipc.NewError(ipc.CodeUnsupported, "项目内暂不支持 Agent："+agentID)
	}
	return filepath.Join(projectPath, sub, "skills"), nil
}
