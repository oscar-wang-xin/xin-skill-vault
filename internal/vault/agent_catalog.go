package vault

import (
	"os"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/ipc"
)

// GetAgentCatalog 返回 Go 侧的 Agent 单一清单，并按本机目录计算 detected。
func (s *Service) GetAgentCatalog() []ipc.AgentCatalogDTO {
	out := make([]ipc.AgentCatalogDTO, 0, len(agents.Entries))
	for _, entry := range agents.Entries {
		path := s.paths.ExpandPath(entry.Path)
		detected := false
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			detected = true
		}
		projectDir, _ := agents.ProjectDir(entry.ID)
		out = append(out, ipc.AgentCatalogDTO{
			ID: entry.ID, Name: entry.Name, Path: entry.Path, Icon: entry.Icon, Short: entry.Short,
			ProjectDir: projectDir, Detected: detected, Enabled: detected,
		})
	}
	return out
}
