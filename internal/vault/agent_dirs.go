package vault

import (
	"encoding/json"

	"xinskillvault/internal/ipc"
)

// GetAgentDirState 读取用户自定义目录和系统项覆盖。
func (s *Service) GetAgentDirState() (ipc.AgentDirStateDTO, error) {
	state := ipc.AgentDirStateDTO{User: []ipc.AgentDirDTO{}, Overrides: map[string]map[string]any{}}
	if s.conn == nil {
		return state, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT id, data FROM agent_user_dirs ORDER BY id")
	if err != nil {
		return state, ipc.Wrap(ipc.CodeDB, "读取 Agent 目录失败", err)
	}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return state, ipc.Wrap(ipc.CodeDB, "解析 Agent 目录失败", err)
		}
		var dir ipc.AgentDirDTO
		if err := json.Unmarshal([]byte(raw), &dir); err != nil {
			rows.Close()
			return state, ipc.Wrap(ipc.CodeParse, "Agent 目录 JSON 不合法", err)
		}
		if dir.ID == "" {
			dir.ID = id
		}
		state.User = append(state.User, dir)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return state, ipc.Wrap(ipc.CodeDB, "遍历 Agent 目录失败", err)
	}
	overrideRows, err := s.conn.Query("SELECT agent_id, patch FROM agent_dir_overrides ORDER BY agent_id")
	if err != nil {
		return state, ipc.Wrap(ipc.CodeDB, "读取 Agent 覆盖失败", err)
	}
	for overrideRows.Next() {
		var agentID, raw string
		if err := overrideRows.Scan(&agentID, &raw); err != nil {
			overrideRows.Close()
			return state, ipc.Wrap(ipc.CodeDB, "解析 Agent 覆盖失败", err)
		}
		var patch map[string]any
		if err := json.Unmarshal([]byte(raw), &patch); err != nil {
			overrideRows.Close()
			return state, ipc.Wrap(ipc.CodeParse, "Agent 覆盖 JSON 不合法", err)
		}
		state.Overrides[agentID] = patch
	}
	overrideRows.Close()
	if err := overrideRows.Err(); err != nil {
		return state, ipc.Wrap(ipc.CodeDB, "遍历 Agent 覆盖失败", err)
	}
	return state, nil
}

// SaveAgentDirState 用整份状态覆盖用户目录与覆盖表。
func (s *Service) SaveAgentDirState(state ipc.AgentDirStateDTO) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始 Agent 目录事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM agent_user_dirs"); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清空 Agent 目录失败", err)
	}
	for _, dir := range state.User {
		if dir.ID == "" {
			continue
		}
		raw, err := json.Marshal(dir)
		if err != nil {
			return ipc.Wrap(ipc.CodeParse, "序列化 Agent 目录失败", err)
		}
		if _, err := tx.Exec("INSERT INTO agent_user_dirs(id, data) VALUES (?, ?)", dir.ID, string(raw)); err != nil {
			return ipc.Wrap(ipc.CodeDB, "保存 Agent 目录失败", err)
		}
	}
	if _, err := tx.Exec("DELETE FROM agent_dir_overrides"); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清空 Agent 覆盖失败", err)
	}
	for agentID, patch := range state.Overrides {
		raw, err := json.Marshal(patch)
		if err != nil {
			return ipc.Wrap(ipc.CodeParse, "序列化 Agent 覆盖失败", err)
		}
		if _, err := tx.Exec("INSERT INTO agent_dir_overrides(agent_id, patch) VALUES (?, ?)", agentID, string(raw)); err != nil {
			return ipc.Wrap(ipc.CodeDB, "保存 Agent 覆盖失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "提交 Agent 目录失败", err)
	}
	return nil
}
