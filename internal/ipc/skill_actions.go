package ipc

// SetSkillEnabledRequest 持久化单个技能的启用状态。
type SetSkillEnabledRequest struct {
	SkillID string `json:"skillId"`
	Enabled bool   `json:"enabled"`
}

// SetSkillTagsRequest 替换单个技能的全部标签。
type SetSkillTagsRequest struct {
	SkillID string   `json:"skillId"`
	Tags    []string `json:"tags"`
}
