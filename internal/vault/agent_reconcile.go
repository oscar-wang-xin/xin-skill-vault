package vault

import (
	"strings"
	"time"

	"xinskillvault/internal/ipc"
)

// reconcileScannedAgentRelations 把 Agent 目录扫描结果同步到 skill_agents。
// 只对本次成功读取的 Agent 目录生效，避免临时权限错误把关系误删。
func (s *Service) reconcileScannedAgentRelations(
	scanned map[string]bool,
	targets []ipc.ScanTarget,
	entries []ipc.AgentDirEntry,
	bySlug map[string]ipc.SkillDTO,
) error {
	active := make(map[string]map[string]ipc.AgentDirEntry)
	for _, entry := range entries {
		if !scanned[entry.AgentID] || entry.Disabled {
			continue
		}
		switch entry.Status {
		case "linked", "copy", "changed":
		default:
			continue
		}
		if _, ok := bySlug[entry.Slug]; !ok {
			continue
		}
		if active[entry.AgentID] == nil {
			active[entry.AgentID] = make(map[string]ipc.AgentDirEntry)
		}
		active[entry.AgentID][entry.Slug] = entry
	}

	targetByID := make(map[string]ipc.ScanTarget, len(targets))
	for _, target := range targets {
		targetByID[target.ID] = target
	}

	ids := make([]string, 0, len(scanned))
	for id := range scanned {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	tx, err := s.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(
		"SELECT skill_id, agent_id FROM skill_agents WHERE agent_id IN ("+strings.Join(placeholders, ",")+")",
		args...,
	)
	if err != nil {
		return err
	}
	type relationKey struct {
		skillID string
		agentID string
	}
	existing := make(map[relationKey]bool)
	for rows.Next() {
		var skillID, agentID string
		if err := rows.Scan(&skillID, &agentID); err != nil {
			rows.Close()
			return err
		}
		existing[relationKey{skillID: skillID, agentID: agentID}] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	keep := make(map[relationKey]bool)
	for agentID, slugs := range active {
		target, ok := targetByID[agentID]
		if !ok {
			continue
		}
		if _, err := tx.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)
ON CONFLICT(id) DO UPDATE SET name = excluded.name, path = excluded.path, detected = 1`,
			target.ID, target.Name, target.ID, target.Path); err != nil {
			return err
		}
		for slug, entry := range slugs {
			skill := bySlug[slug]
			mode := "copy"
			if entry.Linked {
				mode = "link"
			}
			key := relationKey{skillID: skill.ID, agentID: agentID}
			keep[key] = true
			if _, err := tx.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(skill_id, agent_id) DO UPDATE SET
  mode = excluded.mode,
  target_path = excluded.target_path`,
				skill.ID, agentID, mode, entry.Path, now); err != nil {
				return err
			}
		}
	}

	for key := range existing {
		if keep[key] {
			continue
		}
		if !scanned[key.agentID] {
			continue
		}
		// 扫描只覆盖启用目录；目标在 .disabled 里的关系要保留，不能当成失效清掉。
		if _, err := tx.Exec(
			"DELETE FROM skill_agents WHERE skill_id = ? AND agent_id = ?",
			key.skillID, key.agentID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
