package ipc

// DiscoveredAgentDirDTO 是本机扫描发现的一个技能目录。
type DiscoveredAgentDirDTO struct {
	// Path 是技能目录的绝对路径。
	Path string `json:"path"`
	// Root 是它所属配置根，用于展示。
	Root string `json:"root"`
	// Name 是根据配置根推断的名字，可直接作为 Agent 名。
	Name string `json:"name"`
	// Count 是目录里形如技能的条目数量。
	Count int `json:"count"`
	// Sample 是前几个技能名。
	Sample []string `json:"sample,omitempty"`
	// Known 表示这条目录已经在内置清单或用户配置里，不需要再加。
	Known bool `json:"known"`
	// PresetID 是该目录命中的内置 Agent id；不在清单里时为空。
	PresetID string `json:"presetId,omitempty"`
}
