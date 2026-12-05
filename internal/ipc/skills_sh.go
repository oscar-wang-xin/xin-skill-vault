package ipc

// SkillsShInstallRequest 从 skills.sh 条目安装：source 是 owner/repo，skillID 是仓库内技能目录名。
type SkillsShInstallRequest struct {
	Source  string `json:"source"`
	SkillID string `json:"skillId"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Update  bool   `json:"update"`
	// Resolve 同名冲突的处理方式，含义同 InstallArchiveRequest.Resolve。
	Resolve string `json:"resolve,omitempty"`
}
