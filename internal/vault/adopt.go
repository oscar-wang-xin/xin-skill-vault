package vault

import (
	"os"
	"path/filepath"

	"xinskillvault/internal/ipc"
)

// AdoptAgentSkill 把一个未纳管的 Agent 技能导入技能库，并记录为当前 Agent 的副本。
// 与单纯 Import 的区别：导入后该项目/Agent 仍保留原目录，后续可在分发矩阵里管理。
func (s *Service) AdoptAgentSkill(req ipc.AgentSkillRequest) (ipc.AgentSkillResult, error) {
	s.beginOp()
	defer s.endOp()
	if req.AgentID == "" {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeInvalidArg, "接管技能需要指定 Agent")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return ipc.AgentSkillResult{}, err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return ipc.AgentSkillResult{}, err
	}
	source := filepath.Join(root, slug)
	if info, err := os.Lstat(source); err != nil {
		return ipc.AgentSkillResult{}, ipc.Wrap(ipc.CodeNotFound, "Agent 技能目录不存在", err)
	} else if info.Mode()&os.ModeSymlink != 0 {
		return ipc.AgentSkillResult{}, ipc.NewError(ipc.CodeConflict, "链接目录不能直接接管，请先解除链接")
	}
	result, err := s.ImportAgentSkill(req)
	if err != nil {
		return result, err
	}
	if err := s.recordDistribution(result.SkillID, ipc.DistributeTarget{
		ID: req.AgentID, Name: req.AgentID, Path: root,
	}, source, "copy"); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "技能已导入，但记录分发关系失败", err)
	}
	return result, nil
}
