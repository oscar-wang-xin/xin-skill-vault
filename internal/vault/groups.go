package vault

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"xinskillvault/internal/ipc"
)

// ListSkillGroups 返回全部组合及其技能/Agent 关系。
func (s *Service) ListSkillGroups() ([]ipc.SkillGroupDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT id, name, description, COALESCE(tags, '[]'), color, icon, preset, created_at FROM skill_groups ORDER BY created_at ASC")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取组合失败", err)
	}
	out := make([]ipc.SkillGroupDTO, 0)
	index := map[string]int{}
	for rows.Next() {
		var g ipc.SkillGroupDTO
		var preset int
		var tags string
		if err := rows.Scan(&g.ID, &g.Name, &g.Desc, &tags, &g.Color, &g.Icon, &preset, &g.Created); err != nil {
			rows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析组合失败", err)
		}
		g.Preset = preset != 0
		g.Tags = decodeGroupTags(tags)
		g.Skills = []string{}
		g.Agents = []string{}
		index[g.ID] = len(out)
		out = append(out, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历组合失败", err)
	}
	skillRows, err := s.conn.Query("SELECT group_id, skill_id FROM skill_group_skills ORDER BY skill_id")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取组合技能失败", err)
	}
	for skillRows.Next() {
		var groupID, skillID string
		if err := skillRows.Scan(&groupID, &skillID); err != nil {
			skillRows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析组合技能失败", err)
		}
		if i, ok := index[groupID]; ok {
			out[i].Skills = append(out[i].Skills, skillID)
		}
	}
	skillRows.Close()
	if err := skillRows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历组合技能失败", err)
	}
	agentRows, err := s.conn.Query("SELECT group_id, agent_id FROM skill_group_agents ORDER BY agent_id")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取组合 Agent 失败", err)
	}
	for agentRows.Next() {
		var groupID, agentID string
		if err := agentRows.Scan(&groupID, &agentID); err != nil {
			agentRows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析组合 Agent 失败", err)
		}
		if i, ok := index[groupID]; ok {
			out[i].Agents = append(out[i].Agents, agentID)
		}
	}
	agentRows.Close()
	if err := agentRows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历组合 Agent 失败", err)
	}
	return out, nil
}

func (s *Service) groupNameExists(name, excludeID string) (bool, error) {
	var id string
	err := s.conn.QueryRow("SELECT id FROM skill_groups WHERE name = ? AND id <> ?", name, excludeID).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) writeGroupRelations(tx *sql.Tx, groupID string, skills, agents []string) error {
	if _, err := tx.Exec("DELETE FROM skill_group_skills WHERE group_id = ?", groupID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM skill_group_agents WHERE group_id = ?", groupID); err != nil {
		return err
	}
	for _, skillID := range uniqueStrings(skills) {
		if _, err := tx.Exec("INSERT OR IGNORE INTO skill_group_skills(group_id, skill_id) VALUES (?, ?)", groupID, skillID); err != nil {
			return err
		}
	}
	for _, agentID := range uniqueStrings(agents) {
		if _, err := tx.Exec("INSERT OR IGNORE INTO skill_group_agents(group_id, agent_id) VALUES (?, ?)", groupID, agentID); err != nil {
			return err
		}
	}
	return nil
}

func uniqueStrings(values []string) []string {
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

func encodeGroupTags(tags []string) string {
	body, err := json.Marshal(uniqueStrings(tags))
	if err != nil {
		return "[]"
	}
	return string(body)
}

func decodeGroupTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return []string{}
	}
	return uniqueStrings(tags)
}

// CreateSkillGroup 新建组合；名称必须唯一。
var groupIDSeq atomic.Uint64

func (s *Service) CreateSkillGroup(req ipc.SkillGroupRequest) (ipc.SkillGroupDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.SkillGroupDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "组合名称不能为空")
	}
	exists, err := s.groupNameExists(name, "")
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查组合名称失败", err)
	}
	if exists {
		return out, ipc.NewError(ipc.CodeConflict, "组合名称已存在")
	}
	id := fmt.Sprintf("g_%d_%d", time.Now().UnixNano(), groupIDSeq.Add(1))
	now := time.Now().UTC().Format(time.RFC3339)
	color := strings.TrimSpace(req.Color)
	if color == "" {
		color = "#64748B"
	}
	icon := strings.TrimSpace(req.Icon)
	if icon == "" {
		icon = "layers"
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "开始组合事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO skill_groups(id, name, description, tags, color, icon, preset, created_at) VALUES (?, ?, ?, ?, ?, ?, 0, ?)",
		id, name, strings.TrimSpace(req.Desc), encodeGroupTags(req.Tags), color, icon, now); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "创建组合失败", err)
	}
	if err := s.writeGroupRelations(tx, id, req.Skills, req.Agents); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "保存组合关系失败", err)
	}
	if err := tx.Commit(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "提交组合失败", err)
	}
	out = ipc.SkillGroupDTO{ID: id, Name: name, Desc: strings.TrimSpace(req.Desc), Tags: uniqueStrings(req.Tags), Color: color, Icon: icon, Created: now, Skills: uniqueStrings(req.Skills), Agents: uniqueStrings(req.Agents)}
	return out, nil
}

// UpdateSkillGroup 更新组合字段与关系；preset 组合也允许改名称以外内容。
func (s *Service) UpdateSkillGroup(req ipc.SkillGroupRequest) (ipc.SkillGroupDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.SkillGroupDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if strings.TrimSpace(req.ID) == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "缺少组合 ID")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "组合名称不能为空")
	}
	exists, err := s.groupNameExists(name, req.ID)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "检查组合名称失败", err)
	}
	if exists {
		return out, ipc.NewError(ipc.CodeConflict, "组合名称已存在")
	}
	var created string
	if err := s.conn.QueryRow("SELECT created_at FROM skill_groups WHERE id = ?", req.ID).Scan(&created); err == sql.ErrNoRows {
		return out, ipc.NewError(ipc.CodeNotFound, "组合不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取组合失败", err)
	}
	color := strings.TrimSpace(req.Color)
	if color == "" {
		color = "#64748B"
	}
	icon := strings.TrimSpace(req.Icon)
	if icon == "" {
		icon = "layers"
	}
	tx, err := s.conn.Begin()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "开始组合事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE skill_groups SET name = ?, description = ?, tags = ?, color = ?, icon = ? WHERE id = ?", name, strings.TrimSpace(req.Desc), encodeGroupTags(req.Tags), color, icon, req.ID); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "更新组合失败", err)
	}
	if err := s.writeGroupRelations(tx, req.ID, req.Skills, req.Agents); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "保存组合关系失败", err)
	}
	if err := tx.Commit(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "提交组合失败", err)
	}
	out = ipc.SkillGroupDTO{ID: req.ID, Name: name, Desc: strings.TrimSpace(req.Desc), Tags: uniqueStrings(req.Tags), Color: color, Icon: icon, Created: created, Skills: uniqueStrings(req.Skills), Agents: uniqueStrings(req.Agents)}
	return out, nil
}

// DeleteSkillGroup 删除组合及其关系。
func (s *Service) DeleteSkillGroup(id string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if strings.TrimSpace(id) == "" {
		return ipc.NewError(ipc.CodeInvalidArg, "缺少组合 ID")
	}
	if _, err := s.conn.Exec("DELETE FROM skill_groups WHERE id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除组合失败", err)
	}
	return nil
}
