package vault

import (
	"encoding/json"
	"log/slog"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/ipc"
)

// GetAgentCatalog 返回 Go 侧的 Agent 单一清单，并按本机目录计算 detected / residual。
//
// detected 表示 Agent 本体已安装（见 agents.Installed），residual 表示只留下目录痕迹
// 而未检测到本体（见 agents.Residual）。enabled 默认与 detected 一致，但尊重用户在
// agent_dir_overrides 中保存的启用状态，不因每次扫描而重置用户选择。
func (s *Service) GetAgentCatalog() []ipc.AgentCatalogDTO {
	finder := agents.NewBinFinder(s.paths.Home)
	enabledOverrides := s.agentEnabledOverrides()
	out := make([]ipc.AgentCatalogDTO, 0, len(agents.Entries))
	for _, entry := range agents.Entries {
		defaultPath := s.paths.ExpandPath(entry.Path)
		path := agents.SkillsPath(entry, s.paths.Home, defaultPath)
		displayPath := entry.Path
		// 配置解析出的路径与默认值不同时，展示真实路径，并把库里存的旧默认值纠正过来。
		if path != defaultPath {
			displayPath = path
			if s.conn != nil {
				if _, err := s.conn.Exec("UPDATE agents SET path = ? WHERE id = ? AND path = ?", path, entry.ID, defaultPath); err != nil {
					slog.Warn("update resolved agent path failed", "id", entry.ID, "error", err)
				}
			}
		}
		// 探测用实际展开后的路径；cherry 已替换成重定位后的目录。
		probe := entry
		probe.Path = path
		expand := func(string) string { return path }
		detected := finder.Installed(probe, expand)
		residual := finder.Residual(probe, expand, detected)
		enabled := detected
		if v, ok := enabledOverrides[entry.ID]; ok {
			enabled = v
		}
		projectDir, _ := agents.ProjectDir(entry.ID)
		out = append(out, ipc.AgentCatalogDTO{
			ID: entry.ID, Name: entry.Name, Path: displayPath, Icon: entry.Icon, Short: entry.Short,
			ProjectDir: projectDir, Detected: detected, Residual: residual, Enabled: enabled,
		})
	}
	return out
}

// agentEnabledOverrides 一次读取所有用户对系统预置项的 enabled 覆盖。
func (s *Service) agentEnabledOverrides() map[string]bool {
	out := map[string]bool{}
	if s.conn == nil {
		return out
	}
	rows, err := s.conn.Query("SELECT agent_id, patch FROM agent_dir_overrides")
	if err != nil {
		slog.Warn("read agent overrides failed", "error", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			slog.Warn("scan agent override failed", "error", err)
			continue
		}
		var patch map[string]any
		if err := json.Unmarshal([]byte(raw), &patch); err != nil {
			continue
		}
		if v, ok := patch["enabled"].(bool); ok {
			out[id] = v
		}
	}
	return out
}
