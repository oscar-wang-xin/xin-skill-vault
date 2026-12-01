package ipc

// SkillContent 是技能详情抽屉读取的 SKILL.md。
type SkillContent struct {
	SkillID string `json:"skillId"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Hash    string `json:"hash"`
	Content string `json:"content"`
}

// SaveSkillContentRequest 保存 SKILL.md；旧内容会进入 snapshots。
type SaveSkillContentRequest struct {
	SkillID string `json:"skillId"`
	Content string `json:"content"`
}

// SkillVersion 是 snapshots/<slug>/<timestamp>/SKILL.md 的一条记录。
type SkillVersion struct {
	ID        string `json:"id"`
	SkillID   string `json:"skillId"`
	Slug      string `json:"slug"`
	CreatedAt string `json:"createdAt"`
	SizeBytes int64  `json:"sizeBytes"`
}

// RestoreSkillVersionRequest 恢复某个快照。
type RestoreSkillVersionRequest struct {
	SkillID   string `json:"skillId"`
	VersionID string `json:"versionId"`
}

// SkillNote 是技能的个人笔记。
type SkillNote struct {
	SkillID   string `json:"skillId"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updatedAt"`
}

// SaveSkillNoteRequest 保存技能笔记。
type SaveSkillNoteRequest struct {
	SkillID string `json:"skillId"`
	Body    string `json:"body"`
}
