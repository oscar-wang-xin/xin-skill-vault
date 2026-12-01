package vault

import (
	"fmt"
	"os"
	"path/filepath"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// CheckDrift 检查每个分发目标是否仍与技能库一致。
// - link：目标必须仍指向源目录
// - copy：SKILL.md / 文件指纹必须与源一致
func (s *Service) CheckDrift() (ipc.DriftResult, error) {
	s.beginOp()
	defer s.endOp()
	result := ipc.DriftResult{Items: []ipc.DriftItem{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}

	rows, err := s.conn.Query(`
SELECT sa.skill_id, s.name, sa.agent_id, COALESCE(a.name, ''), sa.target_path, sa.mode, s.path
FROM skill_agents sa
JOIN skills s ON s.id = sa.skill_id
LEFT JOIN agents a ON a.id = sa.agent_id`)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取分发关系失败", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			skillID, skillName, agentID, agentName, target, mode, source string
		)
		if err := rows.Scan(&skillID, &skillName, &agentID, &agentName, &target, &mode, &source); err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "解析分发关系失败", err)
		}
		result.Checked++
		target = filepath.Clean(target)
		source = filepath.Clean(source)

		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				result.Items = append(result.Items, ipc.DriftItem{
					SkillID: skillID, SkillName: skillName, AgentID: agentID, AgentName: agentName,
					Path: target, Status: "missing", Detail: "目标不存在",
				})
				continue
			}
			return result, ipc.Wrap(ipc.CodeIO, "检查目标失败", err)
		}

		if mode == "link" {
			if !fsx.IsLinkTo(target, source) {
				result.Items = append(result.Items, ipc.DriftItem{
					SkillID: skillID, SkillName: skillName, AgentID: agentID, AgentName: agentName,
					Path: target, Status: "changed", Detail: "链接已不再指向技能库",
				})
			}
			continue
		}

		targetMeta, err := fsx.ReadSkill(target)
		if err != nil {
			result.Items = append(result.Items, ipc.DriftItem{
				SkillID: skillID, SkillName: skillName, AgentID: agentID, AgentName: agentName,
				Path: target, Status: "changed", Detail: fmt.Sprintf("目标无法读取：%v", err),
			})
			continue
		}
		// 每次都以源目录当前内容为准，避免 DB 里的旧 hash 掩盖源更新。
		sourceMeta, err := fsx.ReadSkill(source)
		if err != nil {
			result.Items = append(result.Items, ipc.DriftItem{
				SkillID: skillID, SkillName: skillName, AgentID: agentID, AgentName: agentName,
				Path: target, Status: "changed", Detail: "技能源目录无法读取",
			})
			continue
		}
		if targetMeta.Hash != sourceMeta.Hash {
			result.Items = append(result.Items, ipc.DriftItem{
				SkillID: skillID, SkillName: skillName, AgentID: agentID, AgentName: agentName,
				Path: target, Status: "changed", Detail: "副本内容与技能库不一致",
			})
		}
	}
	if err := rows.Err(); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "遍历分发关系失败", err)
	}
	return result, nil
}
