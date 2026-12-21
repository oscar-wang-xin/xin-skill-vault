package ipc

// ExportResult 是保存对话框的结果；Path 为空且 Canceled 为 true 表示用户取消。
type ExportResult struct {
	Path     string `json:"path,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

// ScanTarget 是前端传入的一个 Agent 技能目录。
type ScanTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// ScanAgentDirsRequest 请求扫描一批 Agent 技能目录。
type ScanAgentDirsRequest struct {
	Targets []ScanTarget `json:"targets"`
}

// AgentFinding 是 Agent 目录与技能库之间的一处差异。
type AgentFinding struct {
	ID        string `json:"id"`
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	SkillID   string `json:"skillId,omitempty"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Status    string `json:"status"` // changed / missing / unmanaged
	Hash      string `json:"hash,omitempty"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// AgentDirEntry 是 Agent 技能目录中的一个实际技能条目，包含未纳管项。
type AgentDirEntry struct {
	ID         string `json:"id"`
	AgentID    string `json:"agentId"`
	AgentName  string `json:"agentName"`
	AgentPath  string `json:"agentPath"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`   // dir / link
	Status     string `json:"status"` // linked / copy / changed / unmanaged / invalid / foreign-link
	Linked     bool   `json:"linked"`
	Managed    bool   `json:"managed"`
	Disabled   bool   `json:"disabled,omitempty"`
	Hash       string `json:"hash,omitempty"`
	SizeBytes  int64  `json:"sizeBytes,omitempty"`
	LinkTarget string `json:"linkTarget,omitempty"`
	Detail     string `json:"detail,omitempty"`
	// Mode / InstalledAt 来自分发关系表：这条技能当初是链接还是复制进来的、什么时候分的。
	Mode        string `json:"mode,omitempty"`        // link / copy
	InstalledAt string `json:"installedAt,omitempty"` // UTC RFC3339
}

// ScanAgentDirsResult 汇总一次 Agent 目录扫描。
type ScanAgentDirsResult struct {
	Findings []AgentFinding  `json:"findings"`
	Entries  []AgentDirEntry `json:"entries"`
	Scanned  int             `json:"scanned"`
	Same     int             `json:"same"`
	Errors   []ScanError     `json:"errors"`
}

// AgentSkillRequest 从某个 Agent 目录导入或更新一个技能。
type AgentSkillRequest struct {
	AgentID            string `json:"agentId"`
	AgentPath          string `json:"agentPath"`
	Slug               string `json:"slug"`
	Update             bool   `json:"update"`
	Mode               string `json:"mode,omitempty"`               // keep / link
	RecordDistribution bool   `json:"recordDistribution,omitempty"` // 导入后记录当前 Agent
}

// AgentSkillResult 是导入/更新结果。
type AgentSkillResult struct {
	SkillID string `json:"skillId"`
	Slug    string `json:"slug"`
	Action  string `json:"action"` // imported / updated
}

// AgentSkillToggleRequest 启用/禁用某个 Agent 目录内的技能。
type AgentSkillToggleRequest struct {
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
	Enabled   bool   `json:"enabled"`
}

// AgentSkillDeleteRequest 删除某个 Agent 目录内的技能副本。
type AgentSkillDeleteRequest struct {
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
	Disabled  bool   `json:"disabled,omitempty"`
}

// AgentSkillDeleteResult 汇总一次 Agent 技能删除。
// CascadedLinks 是随真实目录一起清理的其他 Agent 快捷方式路径。
// Errors 是级联清理时跳过或失败的条目：真实目录仍会被删掉，
// 但这些链接需要用户再看一眼。
type AgentSkillDeleteResult struct {
	CascadedLinks []string    `json:"cascadedLinks,omitempty"`
	Errors        []ScanError `json:"errors,omitempty"`
}

// AgentSkillRepairLinkRequest 把指向已缺失目标的链接重新指向技能库同名技能。
type AgentSkillRepairLinkRequest struct {
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
	Disabled  bool   `json:"disabled,omitempty"`
}

// AgentSkillLinkRequest 把 Agent 本地技能改为指向技能库同名 Skill 的链接。
type AgentSkillLinkRequest struct {
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
	Disabled  bool   `json:"disabled,omitempty"`
}

// AgentSkillUnlinkRequest 解除 Agent 技能与技能库的链接。
type AgentSkillUnlinkRequest struct {
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	AgentPath string `json:"agentPath"`
	Slug      string `json:"slug"`
	Disabled  bool   `json:"disabled,omitempty"`
	Mode      string `json:"mode"` // delete / copy
}
