package ipc

// SkillGroupDTO 是技能库「组合」页签需要的一条记录。
type SkillGroupDTO struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Tags    []string `json:"tags,omitempty"`
	Color   string   `json:"color"`
	Icon    string   `json:"icon"`
	Preset  bool     `json:"preset"`
	Created string   `json:"created"`
	Skills  []string `json:"skills"`
	Agents  []string `json:"agents"`
}

// SkillGroupRequest 新建或更新组合；Update 时 ID 必填。
type SkillGroupRequest struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Desc   string   `json:"desc"`
	Tags   []string `json:"tags,omitempty"`
	Color  string   `json:"color"`
	Icon   string   `json:"icon"`
	Skills []string `json:"skills"`
	Agents []string `json:"agents"`
}
