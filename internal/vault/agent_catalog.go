package vault

import (
	"xinskillvault/internal/agents"
	"xinskillvault/internal/ipc"
)

// GetAgentCatalog 返回 Go 侧的 Agent 单一清单，并按本机目录计算 detected。
//
// 判定按多信号进行（见 agents.Installed）：技能目录、Agent 配置根、可执行文件，
// 任一成立即视为已安装。只认技能目录会把「装了但还没分发过技能」的 Agent 漏掉。
func (s *Service) GetAgentCatalog() []ipc.AgentCatalogDTO {
	out := make([]ipc.AgentCatalogDTO, 0, len(agents.Entries))
	for _, entry := range agents.Entries {
		defaultPath := s.paths.ExpandPath(entry.Path)
		path := agents.SkillsPath(entry, s.paths.Home, defaultPath)
		displayPath := entry.Path
		// 配置解析出的路径与默认值不同时，展示真实路径，并把库里存的旧默认值纠正过来。
		if path != defaultPath {
			displayPath = path
			if s.conn != nil {
				_, _ = s.conn.Exec("UPDATE agents SET path = ? WHERE id = ? AND path = ?", path, entry.ID, defaultPath)
			}
		}
		// 探测用实际展开后的路径；cherry 已替换成重定位后的目录。
		probe := entry
		probe.Path = path
		detected := agents.Installed(probe, func(string) string { return path })
		projectDir, _ := agents.ProjectDir(entry.ID)
		out = append(out, ipc.AgentCatalogDTO{
			ID: entry.ID, Name: entry.Name, Path: displayPath, Icon: entry.Icon, Short: entry.Short,
			ProjectDir: projectDir, Detected: detected, Enabled: detected,
		})
	}
	return out
}
