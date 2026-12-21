package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"xinskillvault/internal/ipc"
)

// ListProjects 返回项目、绑定的 Agent 与技能。
func (s *Service) ListProjects() ([]ipc.ProjectDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT id, name, path, created_at FROM projects ORDER BY created_at DESC")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	defer rows.Close()

	out := make([]ipc.ProjectDTO, 0)
	for rows.Next() {
		var p ipc.ProjectDTO
		if err := rows.Scan(&p.ID, &p.Name, &p.Path, &p.CreatedAt); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析项目失败", err)
		}
		p.Agents = []string{}
		p.Skills = []ipc.ProjectSkillDTO{}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历项目失败", err)
	}
	if err := s.loadProjectRelationsBulk(out); err != nil {
		return nil, err
	}
	return out, nil
}

// loadProjectRelationsBulk 一次读取项目关系，避免项目数 × 技能数的 N+1 查询。
func (s *Service) loadProjectRelationsBulk(projects []ipc.ProjectDTO) error {
	if len(projects) == 0 {
		return nil
	}
	agentsByProject := make(map[string][]string, len(projects))
	rows, err := s.conn.Query("SELECT project_id, agent_id FROM project_agents ORDER BY project_id, agent_id")
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目 Agent 失败", err)
	}
	for rows.Next() {
		var projectID, agentID string
		if err := rows.Scan(&projectID, &agentID); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目 Agent 失败", err)
		}
		agentsByProject[projectID] = append(agentsByProject[projectID], agentID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目 Agent 失败", err)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目 Agent 列表失败", err)
	}

	skillsByProject := make(map[string][]ipc.ProjectSkillDTO, len(projects))
	rows, err = s.conn.Query("SELECT project_id, skill_id, mode FROM project_skills ORDER BY project_id, skill_id")
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目技能失败", err)
	}
	for rows.Next() {
		var projectID string
		var item ipc.ProjectSkillDTO
		if err := rows.Scan(&projectID, &item.SkillID, &item.Mode); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目技能失败", err)
		}
		item.Agents = []string{}
		skillsByProject[projectID] = append(skillsByProject[projectID], item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目技能失败", err)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目技能列表失败", err)
	}

	skillAgents := make(map[string][]string)
	rows, err = s.conn.Query("SELECT project_id, skill_id, agent_id FROM project_skill_agents ORDER BY project_id, skill_id, agent_id")
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目技能 Agent 失败", err)
	}
	for rows.Next() {
		var projectID, skillID, agentID string
		if err := rows.Scan(&projectID, &skillID, &agentID); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目技能 Agent 失败", err)
		}
		key := projectID + "" + skillID
		skillAgents[key] = append(skillAgents[key], agentID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目技能 Agent 失败", err)
	}
	if err := rows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目技能 Agent 列表失败", err)
	}

	for i := range projects {
		p := &projects[i]
		p.Agents = agentsByProject[p.ID]
		if p.Agents == nil {
			p.Agents = []string{}
		}
		items := skillsByProject[p.ID]
		if items == nil {
			items = []ipc.ProjectSkillDTO{}
		}
		for j := range items {
			items[j].Agents = skillAgents[p.ID+""+items[j].SkillID]
			if items[j].Agents == nil {
				items[j].Agents = []string{}
			}
		}
		p.Skills = items
	}
	return nil
}

func (s *Service) loadProjectRelations(p *ipc.ProjectDTO) error {
	agents, err := s.conn.Query("SELECT agent_id FROM project_agents WHERE project_id = ?", p.ID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目 Agent 失败", err)
	}
	for agents.Next() {
		var id string
		if err := agents.Scan(&id); err != nil {
			agents.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目 Agent 失败", err)
		}
		p.Agents = append(p.Agents, id)
	}
	if err := agents.Err(); err != nil {
		agents.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目 Agent 失败", err)
	}
	agents.Close()

	skills, err := s.conn.Query("SELECT skill_id, mode FROM project_skills WHERE project_id = ?", p.ID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目技能失败", err)
	}
	var items []ipc.ProjectSkillDTO
	for skills.Next() {
		var item ipc.ProjectSkillDTO
		if err := skills.Scan(&item.SkillID, &item.Mode); err != nil {
			skills.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目技能失败", err)
		}
		items = append(items, item)
	}
	if err := skills.Err(); err != nil {
		skills.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目技能失败", err)
	}
	if err := skills.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目技能列表失败", err)
	}
	// SQLite 连接池可能只有 1 个连接，必须先把 rows 读完再查关联表。
	for _, item := range items {
		item.Agents, err = s.projectSkillAgents(p.ID, item.SkillID)
		if err != nil {
			return err
		}
		p.Skills = append(p.Skills, item)
	}
	return nil
}

// CreateProject 创建项目索引；只在 DB 建记录，不创建项目目录。
var projectIDSeq atomic.Uint64

func (s *Service) CreateProject(req ipc.CreateProjectRequest) (ipc.ProjectDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.ProjectDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	name := strings.TrimSpace(req.Name)
	path, err := s.projectPath(req.Path)
	if err != nil {
		return out, err
	}
	if name == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "项目名称不能为空")
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM projects WHERE name = ?", name).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查项目名称失败", err)
	}
	if exists > 0 {
		return out, ipc.NewError(ipc.CodeConflict, "项目名称已存在")
	}
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM projects WHERE path = ?", path).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查项目路径失败", err)
	}
	if exists > 0 {
		return out, ipc.NewError(ipc.CodeConflict, "项目路径已存在")
	}

	id := fmt.Sprintf("pr_%d_%d", time.Now().UnixNano(), projectIDSeq.Add(1))
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.conn.Exec("INSERT INTO projects (id, name, path, created_at) VALUES (?, ?, ?, ?)", id, name, path, now); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "创建项目失败", err)
	}
	out = ipc.ProjectDTO{ID: id, Name: name, Path: path, Agents: []string{}, Skills: []ipc.ProjectSkillDTO{}, CreatedAt: now}
	return out, nil
}

// UpdateProject 修改名称或路径；空字段表示不改。
func (s *Service) UpdateProject(req ipc.UpdateProjectRequest) (ipc.ProjectDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.ProjectDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var current ipc.ProjectDTO
	if err := s.conn.QueryRow("SELECT id, name, path, created_at FROM projects WHERE id = ?", req.ID).Scan(&current.ID, &current.Name, &current.Path, &current.CreatedAt); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "项目不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取项目失败", err)
	}
	name := current.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}
	path := current.Path
	if strings.TrimSpace(req.Path) != "" {
		nextPath, err := s.projectPath(req.Path)
		if err != nil {
			return out, err
		}
		path = nextPath
	}
	if path != current.Path {
		var distributed int
		if err := s.conn.QueryRow("SELECT COUNT(*) FROM project_distributions WHERE project_id = ?", req.ID).Scan(&distributed); err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "检查项目分发失败", err)
		}
		if distributed > 0 {
			return out, ipc.NewError(ipc.CodeConflict, "项目已有分发，先移除全部分发再修改路径")
		}
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM projects WHERE name = ? AND id <> ?", name, req.ID).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查项目名称失败", err)
	}
	if exists > 0 {
		return out, ipc.NewError(ipc.CodeConflict, "项目名称已存在")
	}
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM projects WHERE path = ? AND id <> ?", path, req.ID).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查项目路径失败", err)
	}
	if exists > 0 {
		return out, ipc.NewError(ipc.CodeConflict, "项目路径已存在")
	}
	if _, err := s.conn.Exec("UPDATE projects SET name = ?, path = ? WHERE id = ?", name, path, req.ID); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "更新项目失败", err)
	}
	current.Name = name
	current.Path = path
	if err := s.loadProjectRelations(&current); err != nil {
		return out, err
	}
	return current, nil
}

// DeleteProject 先清理项目内已分发的安装件，再删索引与关系；项目目录本身保留。
func (s *Service) DeleteProject(id string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT DISTINCT skill_id FROM project_distributions WHERE project_id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目分发失败", err)
	}
	var skillIDs []string
	for rows.Next() {
		var skillID string
		if err := rows.Scan(&skillID); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目分发失败", err)
		}
		skillIDs = append(skillIDs, skillID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "遍历项目分发失败", err)
	}

	if len(skillIDs) > 0 {
		removed, err := s.RemoveProjectDistribution(ipc.ProjectRemoveRequest{ProjectID: id, SkillIDs: skillIDs})
		if err != nil {
			return err
		}
		if len(removed.Errors) > 0 {
			return ipc.NewError(ipc.CodeIO, "项目内安装件未能全部移除，项目保留")
		}
	}

	res, err := s.conn.Exec("DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除项目失败", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ipc.NewError(ipc.CodeNotFound, "项目不存在")
	}
	return nil
}

func (s *Service) projectSkillAgents(projectID, skillID string) ([]string, error) {
	rows, err := s.conn.Query("SELECT agent_id FROM project_skill_agents WHERE project_id = ? AND skill_id = ?", projectID, skillID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取技能 Agent 失败", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析技能 Agent 失败", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// projectDistributionSkills 读某个项目在某个 Agent 下已分发的技能。
func (s *Service) projectDistributionSkills(projectID, agentID string) ([]string, error) {
	rows, err := s.conn.Query(
		"SELECT DISTINCT skill_id FROM project_distributions WHERE project_id = ? AND agent_id = ?",
		projectID, agentID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目分发失败", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var skillID string
		if err := rows.Scan(&skillID); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析项目分发失败", err)
		}
		out = append(out, skillID)
	}
	return out, rows.Err()
}

// projectRemovalLog 记录一轮多步移除里真正删掉的安装件数量。
//
// 「预检 → 执行 → 失败回报」这三段里，磁盘动作没有事务包住：前面的步骤成功、
// 后面失败时磁盘已经少了一半，这时再说「未修改」就是假话。错误文案必须按这个
// 计数来说，用户才知道要不要刷新、要不要重试。
type projectRemovalLog struct {
	removed int
}

// failure 生成与事实一致的错误：一件都没删才是「未修改」。
func (l projectRemovalLog) failure(subject string, cause error) error {
	if l.removed == 0 {
		if cause != nil {
			return ipc.Wrap(ipc.CodeIO, subject+"失败，项目和磁盘均未修改", cause)
		}
		return ipc.NewError(ipc.CodeIO, subject+"失败，项目和磁盘均未修改")
	}
	message := fmt.Sprintf("%s失败：已移除 %d 个安装件后中断，其余未修改，请刷新后重试", subject, l.removed)
	if cause != nil {
		return ipc.Wrap(ipc.CodeIO, message, cause)
	}
	return ipc.NewError(ipc.CodeIO, message)
}

// SetProjectAgents 替换项目绑定的 Agent；被移除的 Agent 会先清掉项目安装件和技能关系。
func (s *Service) SetProjectAgents(id string, agentIDs []string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	oldRows, err := s.conn.Query("SELECT agent_id FROM project_agents WHERE project_id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目 Agent 失败", err)
	}
	var old []string
	for oldRows.Next() {
		var agentID string
		if err := oldRows.Scan(&agentID); err != nil {
			oldRows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目 Agent 失败", err)
		}
		old = append(old, agentID)
	}
	if err := oldRows.Err(); err != nil {
		oldRows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目 Agent 失败", err)
	}
	if err := oldRows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目 Agent 列表失败", err)
	}
	next := make(map[string]bool, len(agentIDs))
	for _, agentID := range dedupeStrings(agentIDs) {
		next[agentID] = true
	}
	// 磁盘动作按 Agent 逐个执行，没有事务包住：前面的成功、后面失败时
	// 磁盘已经改了一半，错误文案必须按实际删掉的数量来说。
	removal := projectRemovalLog{}
	for _, agentID := range old {
		if next[agentID] {
			continue
		}
		skillIDs, err := s.projectDistributionSkills(id, agentID)
		if err != nil {
			return err
		}
		if len(skillIDs) == 0 {
			continue
		}
		result, err := s.RemoveProjectDistribution(ipc.ProjectRemoveRequest{
			ProjectID: id, SkillIDs: skillIDs, AgentID: agentID,
		})
		removal.removed += result.Removed
		if err != nil {
			return removal.failure("移除旧 Agent 分发", err)
		}
		if len(result.Errors) > 0 {
			return removal.failure("移除旧 Agent 分发", nil)
		}
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始项目事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM project_agents WHERE project_id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理项目 Agent 失败", err)
	}
	for _, agentID := range dedupeStrings(agentIDs) {
		if _, err := tx.Exec("INSERT INTO project_agents (project_id, agent_id) VALUES (?, ?)", id, agentID); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入项目 Agent 失败", err)
		}
	}
	for _, agentID := range old {
		if next[agentID] {
			continue
		}
		if _, err := tx.Exec("DELETE FROM project_skill_agents WHERE project_id = ? AND agent_id = ?", id, agentID); err != nil {
			return ipc.Wrap(ipc.CodeDB, "清理项目技能 Agent 失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "提交项目 Agent 失败", err)
	}
	return nil
}

// SetProjectSkills 替换项目绑定的技能；从项目移除的技能会先清掉安装件。
func (s *Service) SetProjectSkills(id string, skills []ipc.ProjectSkillDTO) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	oldRows, err := s.conn.Query("SELECT skill_id FROM project_skills WHERE project_id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取项目技能失败", err)
	}
	var oldSkills []string
	for oldRows.Next() {
		var skillID string
		if err := oldRows.Scan(&skillID); err != nil {
			oldRows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析项目技能失败", err)
		}
		oldSkills = append(oldSkills, skillID)
	}
	if err := oldRows.Err(); err != nil {
		oldRows.Close()
		return ipc.Wrap(ipc.CodeDB, "遍历项目技能失败", err)
	}
	if err := oldRows.Close(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "关闭项目技能失败", err)
	}
	next := make(map[string]bool, len(skills))
	for _, item := range skills {
		if item.SkillID != "" {
			next[item.SkillID] = true
		}
	}
	removal := projectRemovalLog{}
	var removed []string
	for _, skillID := range oldSkills {
		if !next[skillID] {
			removed = append(removed, skillID)
		}
	}
	if len(removed) > 0 {
		result, err := s.RemoveProjectDistribution(ipc.ProjectRemoveRequest{ProjectID: id, SkillIDs: removed})
		removal.removed += result.Removed
		if err != nil {
			return removal.failure("移除项目技能分发", err)
		}
		if len(result.Errors) > 0 {
			return removal.failure("移除项目技能分发", nil)
		}
	}
	// 技能仍保留在项目里，但支持的 Agent 变少时，也要清掉被移除 Agent 的安装件。
	for _, item := range skills {
		oldAgents, err := s.projectSkillAgents(id, item.SkillID)
		if err != nil {
			return err
		}
		next := make(map[string]bool, len(item.Agents))
		for _, agentID := range item.Agents {
			next[agentID] = true
		}
		for _, agentID := range oldAgents {
			if next[agentID] {
				continue
			}
			result, err := s.RemoveProjectDistribution(ipc.ProjectRemoveRequest{
				ProjectID: id, SkillIDs: []string{item.SkillID}, AgentID: agentID,
			})
			removal.removed += result.Removed
			if err != nil {
				return removal.failure("移除项目技能的部分 Agent 分发", err)
			}
			if len(result.Errors) > 0 {
				return removal.failure("移除项目技能的部分 Agent 分发", nil)
			}
		}
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始项目事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM project_skills WHERE project_id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理项目技能失败", err)
	}
	if _, err := tx.Exec("DELETE FROM project_skill_agents WHERE project_id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "清理项目技能 Agent 关系失败", err)
	}
	seen := map[string]bool{}
	for _, item := range skills {
		if item.SkillID == "" || seen[item.SkillID] {
			continue
		}
		mode := item.Mode
		if mode != "copy" {
			mode = "link"
		}
		if _, err := tx.Exec("INSERT INTO project_skills (project_id, skill_id, mode) VALUES (?, ?, ?)", id, item.SkillID, mode); err != nil {
			return ipc.Wrap(ipc.CodeDB, "写入项目技能失败", err)
		}
		for _, agentID := range dedupeStrings(item.Agents) {
			if _, err := tx.Exec("INSERT INTO project_skill_agents (project_id, skill_id, agent_id) VALUES (?, ?, ?)", id, item.SkillID, agentID); err != nil {
				return ipc.Wrap(ipc.CodeDB, "写入项目技能 Agent 失败", err)
			}
		}
		seen[item.SkillID] = true
	}
	if err := tx.Commit(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "提交项目技能失败", err)
	}
	return nil
}

func (s *Service) projectPath(raw string) (string, error) {
	path := s.paths.ExpandPath(raw)
	if path == "" {
		return "", ipc.NewError(ipc.CodeInvalidArg, "项目路径不能为空")
	}
	path = filepath.Clean(path)
	if filepath.Dir(path) == path || isSystemPath(path) || samePath(path, s.paths.Home) {
		return "", ipc.NewError(ipc.CodePermission, "项目路径不能是系统目录、主目录或磁盘根目录")
	}
	if within(s.paths.Skills, path) || within(s.paths.AppDir, path) {
		return "", ipc.NewError(ipc.CodePermission, "项目路径不能放在技能库或应用数据目录内")
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return "", ipc.NewError(ipc.CodeConflict, "项目路径不是目录")
	}
	return path, nil
}

func dedupeStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
