package ipc

// StorageUsageDTO 是设置页「存储占用」的统计结果，单位字节。
//
// Skills 不含 Trash：回收站目录在技能库下面，两者分开算才不重复。
type StorageUsageDTO struct {
	Skills   int64 `json:"skills"`
	Prompts  int64 `json:"prompts"`
	Trash    int64 `json:"trash"`
	Cache    int64 `json:"cache"`
	Logs     int64 `json:"logs"`
	Backups  int64 `json:"backups"`
	Database int64 `json:"database"`
	Total    int64 `json:"total"`
	// Paths 给「打开目录」按钮用；前端不自己拼路径。
	SkillsPath  string `json:"skillsPath"`
	PromptsPath string `json:"promptsPath"`
	AppPath     string `json:"appPath"`
	// Portable 为 true 表示目录都在程序旁边，不写家目录。
	Portable bool `json:"portable"`
}
