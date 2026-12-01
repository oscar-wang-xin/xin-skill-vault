package vault

import (
	_ "embed"
	"os"
	"path/filepath"
)

// 这些快照只包含公开的市场基础数据，不包含用户技能、配置或分发记录。
// 打包时嵌入二进制；首次启动复制到 ~/.xin-skill-vault/cache，后续启动直接复用。
//
//go:embed bootstrap/market-skills.json
var bootstrapMarketSkills []byte

//go:embed bootstrap/market-about.json
var bootstrapMarketAbout []byte

const bootstrapMarketSource = "https://www.skills.sh/"

// seedBootstrapCache 只在目标缓存不存在时写入，不覆盖用户已经刷新的数据。
func (s *Service) seedBootstrapCache() {
	if len(bootstrapMarketSkills) > 0 {
		writeCacheIfMissing(s.marketCachePath(bootstrapMarketSource), bootstrapMarketSkills)
	}
	if len(bootstrapMarketAbout) > 0 {
		writeCacheIfMissing(marketAboutCachePath(s.paths.AppDir), bootstrapMarketAbout)
	}
}

func writeCacheIfMissing(path string, data []byte) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}
