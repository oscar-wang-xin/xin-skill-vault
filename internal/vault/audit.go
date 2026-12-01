package vault

import (
	"log/slog"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
)

const auditRetention = 2000

// audit 记录一条本地操作；审计写失败不能影响主操作。
func (s *Service) audit(kind, skillID, agentID, detail string) {
	if s.conn == nil {
		return
	}
	_, err := s.conn.Exec("INSERT INTO audit_log(ts, kind, skill_id, agent_id, detail) VALUES (?, ?, ?, ?, ?)",
		time.Now().UTC().Format(time.RFC3339), strings.TrimSpace(kind), strings.TrimSpace(skillID), strings.TrimSpace(agentID), strings.TrimSpace(detail))
	if err != nil {
		slog.Warn("write audit log failed", "kind", kind, "error", err)
		return
	}
	_, _ = s.conn.Exec("DELETE FROM audit_log WHERE id NOT IN (SELECT id FROM audit_log ORDER BY id DESC LIMIT ?)", auditRetention)
}

// ListAudit 返回最近的操作记录。
func (s *Service) ListAudit(limit int) ([]ipc.AuditDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.conn.Query("SELECT id, ts, kind, COALESCE(skill_id,''), COALESCE(agent_id,''), COALESCE(detail,'') FROM audit_log ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取操作记录失败", err)
	}
	defer rows.Close()
	out := make([]ipc.AuditDTO, 0)
	for rows.Next() {
		var item ipc.AuditDTO
		if err := rows.Scan(&item.ID, &item.TS, &item.Kind, &item.SkillID, &item.AgentID, &item.Detail); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析操作记录失败", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
