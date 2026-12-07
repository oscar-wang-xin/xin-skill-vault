package ipc

// DistributionModeDTO 是一个技能在某个 Agent 下的真实分发方式。
type DistributionModeDTO struct {
	SkillID    string `json:"skillId"`
	AgentID    string `json:"agentId"`
	Mode       string `json:"mode"`
	TargetPath string `json:"targetPath"`
}

// SetDistributionModeRequest 切换一个技能在某个 Agent 下的链接/复制方式。
type SetDistributionModeRequest struct {
	SkillID string `json:"skillId"`
	AgentID string `json:"agentId"`
	Mode    string `json:"mode"`
}
