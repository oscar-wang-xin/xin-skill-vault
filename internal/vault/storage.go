package vault

import (
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/ipc"
)

// dirUsage 累加目录下所有普通文件的大小。
//
// 跳过符号链接与 junction：技能分发常用链接，跟进去会把同一份内容重复计数，
// 还有链接环导致无限递归的风险。
func dirUsage(root string, skipTop map[string]bool) int64 {
	if strings.TrimSpace(root) == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && skipTop[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

// GetStorageUsage 统计技能库、提示词、回收站、缓存、日志、备份与数据库的占用。
//
// 全部按目录实际内容计算，不读缓存 —— 设置页看到的必须是磁盘上的真实状态。
func (s *Service) GetStorageUsage() ipc.StorageUsageDTO {
	appDir := s.paths.AppDir
	trashPath := filepath.Join(s.paths.Skills, agentDisabledDir)

	// 用户可以在设置里把提示词目录填成 ~/.xin/prompts，WalkDir 不展开 ~。
	promptRoot := s.paths.ExpandPath(s.promptRoot())
	usage := ipc.StorageUsageDTO{
		// 回收站是技能库的子目录，算技能库时跳过它，避免同一份内容算两遍。
		Skills:      dirUsage(s.paths.Skills, map[string]bool{agentDisabledDir: true}),
		Prompts:     dirUsage(promptRoot, nil),
		Trash:       dirUsage(trashPath, nil),
		Cache:       dirUsage(filepath.Join(appDir, "cache"), nil),
		Logs:        dirUsage(filepath.Join(appDir, "logs"), nil),
		Backups:     dirUsage(filepath.Join(appDir, "backups"), nil),
		SkillsPath:  s.paths.Skills,
		PromptsPath: promptRoot,
		AppPath:     appDir,
		Portable:    s.paths.Portable,
	}
	for _, name := range []string{s.paths.DBFile, s.paths.DBFile + "-wal", s.paths.DBFile + "-shm"} {
		if info, err := os.Stat(name); err == nil {
			usage.Database += info.Size()
		}
	}
	usage.Total = usage.Skills + usage.Prompts + usage.Trash + usage.Cache +
		usage.Logs + usage.Backups + usage.Database
	return usage
}
