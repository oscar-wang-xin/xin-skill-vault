package vault

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// CompareProjectSkill 对比项目内 Agent 副本与技能库副本，供项目页展示同步方向。
func (s *Service) CompareProjectSkill(req ipc.ProjectSkillDiffRequest) (ipc.ProjectSkillDiffDTO, error) {
	s.beginOp()
	defer s.endOp()
	out := ipc.ProjectSkillDiffDTO{ProjectID: req.ProjectID, AgentID: req.AgentID, Slug: req.Slug}
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.ProjectID == "" || req.AgentID == "" || req.Slug == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "缺少项目、Agent 或技能")
	}
	var projectPath string
	if err := s.conn.QueryRow("SELECT path FROM projects WHERE id = ?", req.ProjectID).Scan(&projectPath); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "项目不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	if err := s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", req.Slug).Scan(&out.SkillID, &out.LibraryPath); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "技能库里没有这个技能")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	root, err := projectAgentSkillRoot(projectPath, req.AgentID)
	if err != nil {
		return out, err
	}
	out.TargetPath = filepath.Join(root, req.Slug)
	if _, err := os.Readlink(out.TargetPath); err == nil {
		out.TargetIsLink = true
		if fsx.IsLinkTo(out.TargetPath, out.LibraryPath) {
			out.Status = "link"
		} else {
			out.Status = "invalid"
		}
		return out, nil
	}
	projectMeta, projectErr := fsx.ReadSkill(out.TargetPath)
	libraryMeta, libraryErr := fsx.ReadSkill(out.LibraryPath)
	if os.IsNotExist(projectErr) {
		out.Status = "missing"
		return out, nil
	}
	if projectErr != nil || libraryErr != nil {
		out.Status = "invalid"
		return out, nil
	}
	out.ProjectHash, out.LibraryHash = projectMeta.Hash, libraryMeta.Hash
	out.ProjectVersion, out.LibraryVersion = projectMeta.Version, libraryMeta.Version
	out.ProjectModTime = projectMeta.ModTime.UTC().Format(time.RFC3339)
	out.LibraryModTime = libraryMeta.ModTime.UTC().Format(time.RFC3339)
	switch {
	case projectMeta.Hash == libraryMeta.Hash:
		out.Status = "same"
	case projectMeta.ModTime.After(libraryMeta.ModTime):
		out.Status = "project-newer"
	default:
		out.Status = "library-newer"
	}
	return out, nil
}

// CompareProjectSkills 对一个项目内所有技能/Agent 副本做批量对比，供项目页快速检查。
func (s *Service) CompareProjectSkills(projectID string) ([]ipc.ProjectSkillDiffDTO, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if projectID == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "缺少项目")
	}
	var projectPath string
	if err := s.conn.QueryRow("SELECT path FROM projects WHERE id = ?", projectID).Scan(&projectPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ipc.NewError(ipc.CodeNotFound, "项目不存在")
		}
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	rows, err := s.conn.Query(`SELECT ps.skill_id, s.slug FROM project_skills ps JOIN skills s ON s.id = ps.skill_id WHERE ps.project_id = ?`, projectID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目技能失败", err)
	}
	type pair struct{ id, slug string }
	var pairs []pair
	for rows.Next() {
		var item pair
		if err := rows.Scan(&item.id, &item.slug); err != nil {
			rows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析项目技能失败", err)
		}
		pairs = append(pairs, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, ipc.Wrap(ipc.CodeDB, "遍历项目技能失败", err)
	}
	if err := rows.Close(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "关闭项目技能失败", err)
	}
	agents, err := s.projectAgents(projectID)
	if err != nil {
		return nil, err
	}
	out := make([]ipc.ProjectSkillDiffDTO, 0, len(pairs)*len(agents))
	for _, item := range pairs {
		assigned, err := s.projectSkillAgents(projectID, item.id)
		if err != nil {
			return nil, err
		}
		if len(assigned) == 0 {
			assigned = agents
		}
		for _, agentID := range assigned {
			diff, err := s.CompareProjectSkill(ipc.ProjectSkillDiffRequest{ProjectID: projectID, AgentID: agentID, Slug: item.slug})
			if err != nil {
				continue
			}
			out = append(out, diff)
		}
	}
	return out, nil
}
