package ipc

// SiteSkillInstallRequest 从 skills.sh 的站点技能地址安装。
type SiteSkillInstallRequest struct {
	URL    string `json:"url"`
	Update bool   `json:"update"`
}
