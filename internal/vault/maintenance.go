package vault

import (
	"io/fs"
	"os"
	"path/filepath"

	"xinskillvault/internal/ipc"
)

// RebuildIndex 重新扫描技能库；语义等同 ScanSkills。
func (s *Service) RebuildIndex() (ipc.ScanResult, error) {
	s.beginOp()
	defer s.endOp()
	return s.ScanSkills()
}

// EmptyTrash 清空应用回收站，返回删除的顶层条目数。
func (s *Service) EmptyTrash() (int, error) {
	trash := filepath.Join(s.paths.AppDir, "trash")
	entries, err := os.ReadDir(trash)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, ipc.Wrap(ipc.CodeIO, "读取回收站失败", err)
	}
	removed := 0
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(trash, entry.Name())); err != nil {
			return removed, ipc.Wrap(ipc.CodeIO, "清空回收站失败", err)
		}
		if entry.Name() != trashMetaDir {
			removed++
		}
	}
	return removed, nil
}

// TrashStats 统计回收站顶层条目数与总字节数。
func (s *Service) TrashStats() (ipc.TrashStats, error) {
	trash := filepath.Join(s.paths.AppDir, "trash")
	stats := ipc.TrashStats{}
	entries, err := os.ReadDir(trash)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		return stats, ipc.Wrap(ipc.CodeIO, "读取回收站失败", err)
	}
	for _, entry := range entries {
		if entry.Name() == trashMetaDir {
			continue
		}
		stats.Count++
		err := filepath.WalkDir(filepath.Join(trash, entry.Name()), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				if info, statErr := d.Info(); statErr == nil {
					stats.Bytes += info.Size()
				}
			}
			return nil
		})
		if err != nil {
			return stats, ipc.Wrap(ipc.CodeIO, "统计回收站失败", err)
		}
	}
	return stats, nil
}
