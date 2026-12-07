package ipc

// CompareSkillRequest 对比技能库副本与一个 Agent 目录中的同名技能。
type CompareSkillRequest struct {
	AgentID   string `json:"agentId"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
}

// CompareFile 是单个文件的对比结果；文本超过上限时不返回正文。
type CompareFile struct {
	Path       string `json:"path"`
	Status     string `json:"status"` // same / changed / vault-only / target-only
	VaultSize  int64  `json:"vaultSize"`
	TargetSize int64  `json:"targetSize"`
	Binary     bool   `json:"binary"`
	TooLarge   bool   `json:"tooLarge"`
	VaultText  string `json:"vaultText,omitempty"`
	TargetText string `json:"targetText,omitempty"`
}

// CompareSkillResult 是一次目录级三方对比的摘要与文件列表。
type CompareSkillResult struct {
	SkillID    string        `json:"skillId"`
	Slug       string        `json:"slug"`
	Name       string        `json:"name"`
	VaultPath  string        `json:"vaultPath"`
	TargetPath string        `json:"targetPath"`
	Files      []CompareFile `json:"files"`
	Changed    int           `json:"changed"`
	Same       int           `json:"same"`
	VaultOnly  int           `json:"vaultOnly"`
	TargetOnly int           `json:"targetOnly"`
	Truncated  bool          `json:"truncated"`
}
