package ipc

// ExportPromptsRequest 导出一批提示词到目录。
//
// ID 与 Category 二选一：都给时以 ID 为准，只导那一条的全部版本。
type ExportPromptsRequest struct {
	Dir      string `json:"dir"`
	ID       string `json:"id,omitempty"`
	Category string `json:"category,omitempty"`
}

// ExportPromptsResult 汇总一次导出。
type ExportPromptsResult struct {
	Path  string `json:"path,omitempty"`
	Count int    `json:"count"`
}

// ImportPromptsRequest 从目录导入提示词；空目录表示取消。
type ImportPromptsRequest struct {
	Dir string `json:"dir"`
}

// ImportPromptsResult 汇总一次导入。
//
// Skipped 是「已在库里、按内容相同跳过」，Renamed 是「ID 冲突、换了新 ID」。
type ImportPromptsResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Renamed  int      `json:"renamed"`
	Failed   []string `json:"failed"`
}

// PromptInboxStatusDTO 是提示词收件箱的待导入概览。
// 收件箱是给外部工具（AI 会话、配套 Skill、脚本）往库里送提示词用的固定目录，
// 用户点一次「导入收件箱」完成入库。Count 为 0 时按钮显示为不可用。
type PromptInboxStatusDTO struct {
	Dir    string `json:"dir"`
	Count  int    `json:"count"`
	Exists bool   `json:"exists"`
}

// BuiltinSkillStatusDTO 报告内置配套技能是否已装进技能库。
type BuiltinSkillStatusDTO struct {
	Slug      string `json:"slug"`
	Installed bool   `json:"installed"`
	Dir       string `json:"dir"`
}

// BatchUpdatePromptsRequest 是一次批量修改分类 / 标签的请求。
// Category 为空表示不改分类；AddTags / RemoveTags 只增删指定标签，不整表覆盖。
type BatchUpdatePromptsRequest struct {
	IDs        []string `json:"ids"`
	Category   string   `json:"category"`
	AddTags    []string `json:"addTags"`
	RemoveTags []string `json:"removeTags"`
}

// BatchUpdatePromptsResult 汇总批量修改结果。
type BatchUpdatePromptsResult struct {
	Updated int               `json:"updated"`
	Failed  map[string]string `json:"failed"`
}

// McpDoctorDTO 是「配置 MCP」引导页对本地 MCP server 的探测结果。
// 握手在主程序持有独占锁时进行，用来证明 MCP 进程不依赖主程序、不与锁冲突。
type McpDoctorDTO struct {
	ExePath       string `json:"exePath"`
	Exists        bool   `json:"exists"`
	OK            bool   `json:"ok"`
	ToolCount     int    `json:"toolCount"`
	SkillCount    int    `json:"skillCount"`
	PromptCount   int    `json:"promptCount"`
	ConfigSnippet string `json:"configSnippet,omitempty"`
	Error         string `json:"error,omitempty"`
}
