package ipc

// AgentDirDTO 是 Agent 技能目录的三层配置之一。
type AgentDirDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Short    string `json:"short"`
	Icon     string `json:"icon"`
	Color    string `json:"color"`
	Enabled  bool   `json:"enabled"`
	Preset   bool   `json:"preset"`
	Kind     string `json:"kind"`
	Detected bool   `json:"detected"`
}

// AgentDirStateDTO 保存用户自定义目录与系统项字段级改动。
type AgentDirStateDTO struct {
	User      []AgentDirDTO             `json:"user"`
	Overrides map[string]map[string]any `json:"overrides"`
}
