package ipc

// SkillVersionContentRequest 读某个快照的正文，用于回滚前预览。
type SkillVersionContentRequest struct {
	SkillID   string `json:"skillId"`
	VersionID string `json:"versionId"`
}
