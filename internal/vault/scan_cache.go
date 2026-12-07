package vault

import (
	"log/slog"
	"path/filepath"

	"xinskillvault/internal/fsx"
)

// agentScanCacheLookup 读出 Agent 目录上次扫描留下的指纹与哈希。
//
// 读失败返回 nil：调用方退回全量哈希，扫描结果不变，只是慢一点。
func (s *Service) agentScanCacheLookup() fsx.SkillCacheLookup {
	if s.conn == nil {
		return nil
	}
	rows, err := s.conn.Query("SELECT path, fingerprint, hash FROM scan_cache")
	if err != nil {
		slog.Warn("read agent scan cache", "error", err)
		return nil
	}
	defer rows.Close()

	type entry struct{ fingerprint, hash string }
	byPath := make(map[string]entry)
	for rows.Next() {
		var path, fingerprint, hash string
		if err := rows.Scan(&path, &fingerprint, &hash); err != nil {
			slog.Warn("parse agent scan cache", "error", err)
			return nil
		}
		byPath[filepath.Clean(path)] = entry{fingerprint: fingerprint, hash: hash}
	}
	if err := rows.Err(); err != nil {
		slog.Warn("iterate agent scan cache", "error", err)
		return nil
	}

	return func(dir string) (string, string) {
		if item, ok := byPath[filepath.Clean(dir)]; ok {
			return item.fingerprint, item.hash
		}
		return "", ""
	}
}

// saveAgentScanCache 记录本次成功读取的目录指纹与哈希。
//
// 写失败只记日志：缓存是加速手段，不能影响扫描结果。
func (s *Service) saveAgentScanCache(reads []fsx.SkillRead) {
	if s.conn == nil {
		return
	}
	tx, err := s.conn.Begin()
	if err != nil {
		slog.Warn("start agent scan cache tx", "error", err)
		return
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
INSERT INTO scan_cache (path, fingerprint, hash) VALUES (?, ?, ?)
ON CONFLICT(path) DO UPDATE SET fingerprint = excluded.fingerprint, hash = excluded.hash`)
	if err != nil {
		slog.Warn("prepare agent scan cache", "error", err)
		return
	}
	defer stmt.Close()

	for _, read := range reads {
		if read.Err != nil || read.Meta.Hash == "" || read.Meta.Fingerprint == "" {
			continue
		}
		if _, err := stmt.Exec(filepath.Clean(read.Dir), read.Meta.Fingerprint, read.Meta.Hash); err != nil {
			slog.Warn("write agent scan cache", "path", read.Dir, "error", err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		slog.Warn("commit agent scan cache", "error", err)
	}
}
