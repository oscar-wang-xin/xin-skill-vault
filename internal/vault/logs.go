package vault

import (
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/logs"
)

// ClearLogs 清除 ~/.xin-skill-vault/logs 下的日志。
// 默认保留 error.log，调用方明确要求时才一起删除。
func (s *Service) ClearLogs(req ipc.ClearLogsRequest) (ipc.ClearLogsResult, error) {
	s.beginOp()
	defer s.endOp()
	removed, failed := logs.Clear(logs.Dir(s.paths), req.IncludeErrors)
	return ipc.ClearLogsResult{Removed: removed, Failed: failed}, nil
}
