package vault

import (
	"os"
	"path/filepath"

	"xinskillvault/internal/fsx"
)

// skillDirsToScan 列出 Agent 目录及其 .disabled 子目录下的候选技能目录。
//
// 只做目录发现，不读文件；读取交给 fsx.ReadSkills 并发完成。
// 目录可能比实际要读的多（无效链接等会在决策时跳过），多读一次失败很快，
// 比在决策循环里临时串行读取便宜。
func skillDirsToScan(roots []string) []string {
	var dirs []string
	for _, root := range roots {
		if entries, err := os.ReadDir(root); err == nil {
			for _, entry := range entries {
				dir := filepath.Join(root, entry.Name())
				if entry.IsDir() {
					dirs = append(dirs, dir)
					continue
				}
				// Windows junction 在 DirEntry 上不一定是目录。
				if _, err := os.Readlink(dir); err == nil {
					dirs = append(dirs, dir)
				}
			}
		}
		disabled := filepath.Join(root, agentDisabledDir)
		if entries, err := os.ReadDir(disabled); err == nil {
			for _, entry := range entries {
				dirs = append(dirs, filepath.Join(disabled, entry.Name()))
			}
		}
	}
	return dirs
}

// skillReadCache 是预读结果的按路径索引；未收录的目录退回单次读取。
type skillReadCache map[string]fsx.SkillRead

func (s *Service) newSkillReadCache(dirs []string) skillReadCache {
	reads := fsx.ReadSkills(dirs, fsx.ReadSkillWorkers, s.agentScanCacheLookup())
	s.saveAgentScanCache(reads)
	cache := make(skillReadCache, len(reads))
	for _, read := range reads {
		cache[read.Dir] = read
	}
	return cache
}

func (c skillReadCache) read(dir string) (fsx.SkillMeta, error) {
	if got, ok := c[dir]; ok {
		return got.Meta, got.Err
	}
	return fsx.ReadSkill(dir)
}
