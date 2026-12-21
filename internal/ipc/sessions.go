package ipc

// 会话模块的传输结构。会话只读，不对应任何库表；清理对象是 AI 工具
// 留下的中间文件，删除一律进系统回收站。

// SessionDTO 是会话列表的一行。
type SessionDTO struct {
	ID       string `json:"id"`
	SourceID string `json:"sourceId"`
	Source   string `json:"source"`
	// Project 来自会话文件里的 cwd，读不到时退回目录名。
	Project string `json:"project"`
	Title   string `json:"title"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Updated string `json:"updated"`
}

// SessionUnsupportedDTO 是「知道存在但读不了」的来源。
type SessionUnsupportedDTO struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

// SessionPartialDTO 是「能读，但只覆盖一部分」的来源。
type SessionPartialDTO struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Note  string `json:"note"`
}

// SessionsReportDTO 是一次扫描的结果。
// Missing 是本机没装的来源；Unsupported 是有本地数据但本模块读不了的；
// Partial 是能读但列不全的。
type SessionsReportDTO struct {
	Sessions    []SessionDTO            `json:"sessions"`
	Missing     []string                `json:"missing"`
	Unsupported []SessionUnsupportedDTO `json:"unsupported"`
	Partial     []SessionPartialDTO     `json:"partial"`
	TotalSize   int64                   `json:"totalSize"`
}

// SessionSearchRequest 是全文搜索的入参。Limit 为 0 时后端取 200。
type SessionSearchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

// SessionHitDTO 是命中片段。
type SessionHitDTO struct {
	SourceID string `json:"sourceId"`
	Source   string `json:"source"`
	Project  string `json:"project"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Excerpt  string `json:"excerpt"`
	Updated  string `json:"updated"`
}

// SessionSearchResultDTO 汇总一次搜索。
type SessionSearchResultDTO struct {
	Hits      []SessionHitDTO `json:"hits"`
	Files     int             `json:"files"`
	Scanned   int64           `json:"scanned"`
	Truncated bool            `json:"truncated"`
	TookMS    int64           `json:"tookMs"`
}

// CleanupItemDTO 是一个可清理项。
type CleanupItemDTO struct {
	RuleID   string `json:"ruleId"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Path     string `json:"path"`
	Version  string `json:"version,omitempty"`
	Size     int64  `json:"size"`
	Files    int    `json:"files"`
	Modified string `json:"modified"`
	// Keep 为 true 表示按保留策略留下，删除接口会拒绝。
	Keep     bool   `json:"keep"`
	Risk     string `json:"risk"`
	Evidence string `json:"evidence"`
	// Blocked 是占用该项的进程名；非空时前端禁用勾选，删除接口也会拒绝。
	Blocked string `json:"blocked,omitempty"`
}

// CleanupInfoDTO 是「看得到但不能在本模块删除」的对象。
// Size 为 0 表示未统计（大目录递归统计会让扫描卡住），前端显示「—」。
type CleanupInfoDTO struct {
	Label  string `json:"label"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// CleanupReportDTO 是一次清理扫描的结果。
type CleanupReportDTO struct {
	Items   []CleanupItemDTO `json:"items"`
	Infos   []CleanupInfoDTO `json:"infos"`
	Reclaim int64            `json:"reclaim"`
	Total   int64            `json:"total"`
	Missing []string         `json:"missing"`
}

// CleanupDeleteRequest 是一批待移入回收站的路径。
type CleanupDeleteRequest struct {
	Paths []string `json:"paths"`
}

// CleanupFailureDTO 记录一个没能移动的路径。
type CleanupFailureDTO struct {
	Path string `json:"path"`
	Err  string `json:"err"`
}

// CleanupResultDTO 是移入回收站的结果。文案要写「已移到回收站」，
// 不能写「已删除」。
type CleanupResultDTO struct {
	Moved  []string            `json:"moved"`
	Failed []CleanupFailureDTO `json:"failed"`
	// Skipped 是提交后被跳过的路径（扫描之后已经不存在了）——不是失败，但要让用户知道。
	Skipped []string `json:"skipped"`
}

// SessionDeleteRequest 删除单条会话记录（同样进回收站）。
type SessionDeleteRequest struct {
	Paths []string `json:"paths"`
}

// RevealPathRequest 在系统文件管理器中显示一个已扫描到的路径。
type RevealPathRequest struct {
	Path string `json:"path"`
}
