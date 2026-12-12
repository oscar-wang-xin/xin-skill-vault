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
