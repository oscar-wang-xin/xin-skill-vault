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
	// Path 是技能在仓库里的相对目录（更新已装技能时按记录的位置定位）。
	// nil = 没指定，仍按 SkillID 在归档里找目录；"" = 仓库根目录本身就是技能；
	// "skills/foo" = 该子目录。用指针是为了把「没给」和「仓库根」分开。
	Path *string `json:"path,omitempty"`
}
