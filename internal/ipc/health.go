package ipc

// HealthIssue 是健康检查里的一条问题。
//
// 这是只读检查：只汇总现状，不改任何文件或数据库记录。
type HealthIssue struct {
	// Kind 决定问题类别，前端按它分组与给图标。
	// frontmatter / missing-description / name-mismatch / missing-skill-md /
	// missing-dependency / broken-link / unmanaged-dir
	Kind string `json:"kind"`
	// Severity：error 会让技能无法使用，warn 可用但不完整，info 只是提示。
	Severity string `json:"severity"`
	// Slug 是技能标识；unmanaged-dir 时是目录名。
	Slug string `json:"slug"`
	// Name 是 frontmatter 里的显示名，可能为空。
	Name string `json:"name,omitempty"`
	// Detail 是给人看的一句话说明。
	Detail string `json:"detail"`
	// Target 是相关路径或依赖名，供前端展示与跳转。
	Target string `json:"target,omitempty"`
	// Disabled 表示该技能已被停用。
	Disabled bool `json:"disabled,omitempty"`
}

// HealthCounts 是按类别统计的条数，前端用来画分组标题。
type HealthCounts struct {
	Error int `json:"error"`
	Warn  int `json:"warn"`
	Info  int `json:"info"`
}

// HealthReport 汇总一次技能健康检查。
type HealthReport struct {
	// Checked 是实际检查的技能目录数。
	Checked int           `json:"checked"`
	Issues  []HealthIssue `json:"issues"`
	Counts  HealthCounts  `json:"counts"`
	// Healthy 为 true 表示没有任何 error 与 warn。
	Healthy bool  `json:"healthy"`
	TookMs  int64 `json:"tookMs"`
}
