package ipc

// AuditDTO 是总览「最近活动」需要的一条操作记录。
type AuditDTO struct {
	ID      int64  `json:"id"`
	TS      string `json:"ts"`
	Kind    string `json:"kind"`
	SkillID string `json:"skillId,omitempty"`
	AgentID string `json:"agentId,omitempty"`
	Detail  string `json:"detail,omitempty"`
}
