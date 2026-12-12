package vault

import (
	"log/slog"
	"path/filepath"
	"strings"
	"time"
)

// autoBackupWait 让自动备份避开启动高峰：扫描、Agent 探测都在这之前完成。
var autoBackupWait = 10 * time.Second

// startAutoBackup 每天首次启动时自动备份一份到已配置的外部目录。
//
// 触发条件全部满足才动手：开关打开、目录已配置、今天还没有备份文件。
// 备份与清理都复用现有的导出与轮转逻辑，失败只记日志，不影响启动。
func (s *Service) startAutoBackup() {
	s.lifecycleWG.Add(1)
	go func() {
		defer s.lifecycleWG.Done()
		ctx := s.workContext()
		deadline := time.Now().Add(autoBackupWait)
		for time.Now().Before(deadline) {
			if s.quitting.Load() || ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
		if s.quitting.Load() || ctx.Err() != nil {
			return
		}
		s.runAutoBackup(time.Now())
	}()
}

// runAutoBackup 执行一次「今天的备份」；已存在今天的文件时跳过。
func (s *Service) runAutoBackup(now time.Time) {
	cfg := s.configSnapshot()
	if !cfg.AutoBackupDaily {
		return
	}
	dir := s.paths.ExpandPath(strings.TrimSpace(cfg.BackupDir))
	if dir == "" {
		return
	}
	pattern := filepath.Join(dir, "xin-skill-vault-backup-"+now.Format("20060102")+"-*.zip")
	if matches, err := filepath.Glob(pattern); err == nil && len(matches) > 0 {
		return
	}
	result, err := s.ExportBackupToFolder(dir)
	if err != nil {
		slog.Warn("auto backup failed", "dir", dir, "error", err)
		return
	}
	// 备份成功后按保留份数轮转，避免目录无限增长。
	removed := s.pruneBackups(dir, cfg.BackupKeep)
	slog.Info("auto backup finished", "path", result.Path, "pruned", removed)
}
