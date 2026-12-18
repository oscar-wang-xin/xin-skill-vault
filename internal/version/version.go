package version

// 版本信息集中在这里，避免散落在各处。
// 发布时用 -ldflags "-X xinskillvault/internal/version.AppVersion=x.y.z" 覆盖。
var (
	AppName    = "Xin Skill Vault"
	AppVersion = "0.5.10"
	AppAuthor  = "Oscar"
	// ReleaseRepo 形如 owner/repo；为空表示当前构建没有配置更新源，不访问任何默认仓库。
	// 发布时用 -ldflags "-X xinskillvault/internal/version.ReleaseRepo=owner/repo" 注入。
	ReleaseRepo = "oscar-wang-xin/xin-skill-vault"
)
