package ipc

// ProjectSkillDiffRequest 对比项目内某个 Agent 副本与技能库副本。
type ProjectSkillDiffRequest struct {
	ProjectID string `json:"projectId"`
	AgentID   string `json:"agentId"`
	Slug      string `json:"slug"`
}

// ProjectSkillDiffDTO 描述技能库副本与项目副本的关系。
type ProjectSkillDiffDTO struct {
	ProjectID      string `json:"projectId"`
	AgentID        string `json:"agentId"`
	SkillID        string `json:"skillId"`
	Slug           string `json:"slug"`
	TargetPath     string `json:"targetPath"`
	LibraryPath    string `json:"libraryPath"`
	Status         string `json:"status"` // same / project-newer / library-newer / link / missing / invalid
	TargetIsLink   bool   `json:"targetIsLink"`
	LibraryHash    string `json:"libraryHash,omitempty"`
	ProjectHash    string `json:"projectHash,omitempty"`
	LibraryVersion string `json:"libraryVersion,omitempty"`
	ProjectVersion string `json:"projectVersion,omitempty"`
	LibraryModTime string `json:"libraryModTime,omitempty"`
	ProjectModTime string `json:"projectModTime,omitempty"`
}
