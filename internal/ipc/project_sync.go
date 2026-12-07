package ipc

// ImportProjectSkillRequest 从项目内某个 Agent 目录同步技能回技能库。
type ImportProjectSkillRequest struct {
	ProjectID string `json:"projectId"`
	AgentID   string `json:"agentId"`
	Slug      string `json:"slug"`
	Update    bool   `json:"update"`
}
