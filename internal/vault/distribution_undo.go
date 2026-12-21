package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"xinskillvault/internal/ipc"
)

type distributionUndo struct {
	target     string
	quarantine string
	mode       string
	source     string
	isLink     bool
	moved      bool
}

// detachSkillDistributions 先预检，再把目标移入临时区，最后删关系；任一步失败会回滚文件和关系。
func (s *Service) detachSkillDistributions(skillID string) error {
	_, err := s.detachSkillDistributionsTracked(skillID)
	return err
}

// detachSkillDistributionsTracked 与 detachSkillDistributions 相同，另外返回
// 被清理的 Agent 快捷方式路径，供界面回显「删除了哪些内容」。
func (s *Service) detachSkillDistributionsTracked(skillID string) ([]string, error) {
	if err := s.preflightSkillDistributions(skillID); err != nil {
		return nil, err
	}
	var undo []*distributionUndo
	agentRows, err := s.conn.Query(`SELECT sa.target_path, sa.mode, s.path
FROM skill_agents sa JOIN skills s ON s.id = sa.skill_id WHERE sa.skill_id = ?`, skillID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取 Agent 分发失败", err)
	}
	for agentRows.Next() {
		var target, mode, source string
		if err := agentRows.Scan(&target, &mode, &source); err != nil {
			agentRows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析 Agent 分发失败", err)
		}
		undo = append(undo, &distributionUndo{target: filepath.Clean(target), mode: mode, source: filepath.Clean(source)})
	}
	if err := agentRows.Err(); err != nil {
		agentRows.Close()
		return nil, ipc.Wrap(ipc.CodeDB, "遍历 Agent 分发失败", err)
	}
	if err := agentRows.Close(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "关闭 Agent 分发失败", err)
	}
	projectRows, err := s.conn.Query(`SELECT pd.target_path, pd.mode, s.path
FROM project_distributions pd JOIN skills s ON s.id = pd.skill_id WHERE pd.skill_id = ?`, skillID)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取项目分发失败", err)
	}
	for projectRows.Next() {
		var target, mode, source string
		if err := projectRows.Scan(&target, &mode, &source); err != nil {
			projectRows.Close()
			return nil, ipc.Wrap(ipc.CodeDB, "解析项目分发失败", err)
		}
		undo = append(undo, &distributionUndo{target: filepath.Clean(target), mode: mode, source: filepath.Clean(source)})
	}
	if err := projectRows.Err(); err != nil {
		projectRows.Close()
		return nil, ipc.Wrap(ipc.CodeDB, "遍历项目分发失败", err)
	}
	if err := projectRows.Close(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "关闭项目分发失败", err)
	}
	undoRoot := filepath.Join(s.paths.AppDir, "cache", "undo", fmt.Sprintf("detach-%d", time.Now().UnixNano()))
	if len(undo) > 0 {
		if err := os.MkdirAll(undoRoot, 0o700); err != nil {
			return nil, ipc.Wrap(ipc.CodeIO, "创建回滚目录失败", err)
		}
		defer os.RemoveAll(undoRoot)
	}
	var tracked []string
	for i, item := range undo {
		if _, err := os.Lstat(item.target); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, s.restoreDistributionUndo(undo[:i])
		}
		switch item.mode {
		case "link":
			if err := os.Remove(item.target); err != nil {
				return nil, s.restoreDistributionUndo(undo[:i])
			}
			item.isLink = true
			item.moved = true
			tracked = append(tracked, item.target)
		case "copy":
			item.quarantine = filepath.Join(undoRoot, fmt.Sprintf("%d-%s", i, filepath.Base(item.target)))
			if err := moveDir(item.target, item.quarantine); err != nil {
				return nil, s.restoreDistributionUndo(undo[:i])
			}
			item.moved = true
			tracked = append(tracked, item.target)
		default:
			return nil, s.restoreDistributionUndo(undo[:i])
		}
	}
	tx, err := s.conn.Begin()
	if err != nil {
		_ = s.restoreDistributionUndo(undo)
		return nil, ipc.Wrap(ipc.CodeDB, "开始解除分发事务失败", err)
	}
	if _, err := tx.Exec("DELETE FROM skill_agents WHERE skill_id = ?", skillID); err != nil {
		tx.Rollback()
		_ = s.restoreDistributionUndo(undo)
		return nil, ipc.Wrap(ipc.CodeDB, "解除 Agent 分发失败", err)
	}
	if _, err := tx.Exec("DELETE FROM project_distributions WHERE skill_id = ?", skillID); err != nil {
		tx.Rollback()
		_ = s.restoreDistributionUndo(undo)
		return nil, ipc.Wrap(ipc.CodeDB, "解除项目分发失败", err)
	}
	if err := tx.Commit(); err != nil {
		_ = s.restoreDistributionUndo(undo)
		return nil, ipc.Wrap(ipc.CodeDB, "提交解除分发失败", err)
	}
	s.audit("skill.detach", skillID, "", fmt.Sprintf("targets=%d", len(undo)))
	return tracked, nil
}

func (s *Service) restoreDistributionUndo(items []*distributionUndo) error {
	cfg := s.configSnapshot()
	var firstErr error
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if !item.moved {
			continue
		}
		var err error
		if item.isLink {
			_, err = createDistribution(item.source, item.target, "link", cfg.LinkMode)
		} else if item.quarantine != "" {
			err = moveDir(item.quarantine, item.target)
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return ipc.Wrap(ipc.CodeIO, "解除分发失败，且回滚不完整", firstErr)
	}
	return ipc.NewError(ipc.CodeIO, "解除分发失败，已回滚")
}
