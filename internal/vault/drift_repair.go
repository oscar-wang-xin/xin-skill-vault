package vault

import (
	"os"
	"path/filepath"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// RepairDrift 修复 Agent 分发中的缺失或被修改目标。
// 修复前把旧目标移入 trash；链接始终只指向技能库。
func (s *Service) RepairDrift() (ipc.DistributeResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.DistributeResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}

	rows, err := s.conn.Query(`
SELECT sa.skill_id, sa.agent_id, sa.target_path, sa.mode, s.path, s.slug,
       COALESCE(a.path, '')
FROM skill_agents sa
JOIN skills s ON s.id = sa.skill_id
LEFT JOIN agents a ON a.id = sa.agent_id`)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取分发关系失败", err)
	}
	type item struct {
		skillID, agentID, target, mode, source, slug, agentPath string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.skillID, &it.agentID, &it.target, &it.mode, &it.source, &it.slug, &it.agentPath); err != nil {
			rows.Close()
			return result, ipc.Wrap(ipc.CodeDB, "解析分发关系失败", err)
		}
		items = append(items, it)
	}
	rows.Close()

	linkMode := cfg.LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	for _, it := range items {
		target := filepath.Clean(it.target)
		source := filepath.Clean(it.source)
		agentRoot, rootErr := s.safeAgentRoot(it.agentPath)
		if rootErr != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: rootErr.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		if err := validateRemovalTarget(agentRoot, s.paths.Skills, s.paths.AppDir, target, it.slug); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}

		needsRepair := false
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				needsRepair = true
			} else {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
				if cfg.BatchAbort {
					break
				}
				continue
			}
		} else if it.mode == "link" {
			if !fsx.IsLinkTo(target, source) {
				needsRepair = true
			}
		} else {
			targetMeta, err := fsx.ReadSkill(target)
			if err != nil {
				needsRepair = true
			} else {
				sourceMeta, err := fsx.ReadSkill(source)
				if err != nil {
					result.Errors = append(result.Errors, ipc.ScanError{Path: source, Message: "技能源目录无法读取"})
					continue
				}
				if targetMeta.Hash != sourceMeta.Hash {
					needsRepair = true
				}
			}
		}
		if !needsRepair {
			continue
		}

		if _, err := os.Lstat(target); err == nil {
			if err := s.backupExisting(target, it.slug); err != nil {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
				if cfg.BatchAbort {
					break
				}
				continue
			}
		}
		actualMode, err := createDistribution(source, target, it.mode, linkMode)
		if err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		if _, err := s.conn.Exec("UPDATE skill_agents SET mode = ?, target_path = ? WHERE skill_id = ? AND agent_id = ?",
			actualMode, target, it.skillID, it.agentID); err != nil {
			result.Errors = append(result.Errors, ipc.ScanError{Path: target, Message: err.Error()})
			if cfg.BatchAbort {
				break
			}
			continue
		}
		result.Distributed++
	}
	return result, nil
}
