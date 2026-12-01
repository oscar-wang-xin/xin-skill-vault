package ipc

// SetSkillsEnabledRequest 批量启用/停用技能。
type SetSkillsEnabledRequest struct {
	SkillIDs []string `json:"skillIds"`
	Enabled  bool     `json:"enabled"`
}

// DeleteSkillsRequest 批量删除技能。
type DeleteSkillsRequest struct {
	SkillIDs []string `json:"skillIds"`
}
