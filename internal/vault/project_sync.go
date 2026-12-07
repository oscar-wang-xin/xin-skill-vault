package vault

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"xinskillvault/internal/ipc"
)

// ImportProjectSkill 把项目内的技能目录同步回技能库，复用 Agent 导入路径。
func (s *Service) ImportProjectSkill(req ipc.ImportProjectSkillRequest) (ipc.AgentSkillResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.ProjectID == "" || req.AgentID == "" || req.Slug == "" {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeInvalidArg, "缺少项目、Agent 或技能")
	}
	var projectPath string
	if err := s.conn.QueryRow("SELECT path FROM projects WHERE id = ?", req.ProjectID).Scan(&projectPath); errors.Is(err, sql.ErrNoRows) {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeNotFound, "项目不存在")
	} else if err != nil {
		return ipc.AgentSkillResult{}, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	root, err := projectAgentSkillRoot(projectPath, req.AgentID)
	if err != nil {
		return ipc.AgentSkillResult{}, err
	}
	source := filepath.Join(root, req.Slug)
	if _, err := os.Lstat(source); err != nil {
		return ipc.AgentSkillResult{}, ipc.Wrap(ipc.CodeNotFound, "项目内找不到该技能目录", err)
	}
	if _, err := os.Readlink(source); err == nil {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeConflict, "项目副本是链接，无需反向同步")
	}
	// 复用单技能导入：source 为项目内对应 Agent 的 skills 目录。
	return s.ImportAgentSkill(ipc.AgentSkillRequest{
		AgentID:   req.ProjectID + ":" + req.AgentID,
		AgentPath: filepath.Clean(root),
		Slug:      req.Slug,
		Update:    req.Update,
	})
}
