package ipc

// AgentCatalogDTO 是后端提供的 Agent 清单项。
type AgentCatalogDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Icon       string `json:"icon,omitempty"`
	Short      string `json:"short,omitempty"`
	ProjectDir string `json:"projectDir,omitempty"`
	Detected   bool   `json:"detected"`
	Residual   bool   `json:"residual,omitempty"`
	Enabled    bool   `json:"enabled"`
}
