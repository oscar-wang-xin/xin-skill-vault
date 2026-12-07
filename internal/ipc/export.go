package ipc

// ExportSkillsRequest 导出技能库中的真实目录。
type ExportSkillsRequest struct {
	SkillIDs []string `json:"skillIds"`
}
