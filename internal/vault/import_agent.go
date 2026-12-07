package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ImportAgentSkill 把 Agent 目录中的一个技能复制回技能库。
// Update=true 时替换技能库中的旧副本，旧副本会先进入回收站。
func (s *Service) ImportAgentSkill(req ipc.AgentSkillRequest) (ipc.AgentSkillResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.AgentSkillResult{}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" || slug == "." || slug == ".." || filepath.Base(slug) != slug || strings.ContainsAny(slug, `/\`) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "非法技能 slug")
	}
	agentRoot, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return result, err
	}
	source := filepath.Join(agentRoot, slug)
	if !within(agentRoot, source) || filepath.Dir(source) != filepath.Clean(agentRoot) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "技能来源不在 Agent 目录内")
	}
	mode := strings.TrimSpace(req.Mode)
	if mode != "link" {
		mode = "keep"
	}
	dest := filepath.Join(s.paths.Skills, slug)
	exists := false
	if info, err := os.Lstat(dest); err == nil {
		if !info.IsDir() {
			return result, ipc.NewError(ipc.CodeConflict, "技能库同名路径不是目录")
		}
		exists = true
	} else if !os.IsNotExist(err) {
		return result, ipc.Wrap(ipc.CodeIO, "检查技能库目标失败", err)
	}
	if exists && !req.Update {
		return result, ipc.NewError(ipc.CodeConflict, "技能已在库中："+slug)
	}
	if !exists && req.Update {
		return result, ipc.NewError(ipc.CodeNotFound, "技能库里没有可更新的技能："+slug)
	}
	if exists {
		var sourceTag string
		if err := s.conn.QueryRow("SELECT source FROM skills WHERE slug = ?", slug).Scan(&sourceTag); err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "读取技能来源失败", err)
		}
		if sourceTag == "market" {
			return result, ipc.NewError(ipc.CodePermission, "市场安装的技能请使用市场更新")
		}
	}

	// Agent 里已经是本技能库的链接时不要再次复制，否则会把链接本身当目录处理。
	if fsx.IsLinkTo(source, dest) {
		if !exists {
			return result, ipc.NewError(ipc.CodeNotFound, "Agent 链接指向的技能库目录不存在")
		}
		if _, err := s.ScanSkills(); err != nil {
			return result, err
		}
		if err := s.conn.QueryRow("SELECT id FROM skills WHERE slug = ?", slug).Scan(&result.SkillID); err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "读取技能索引失败", err)
		}
		if req.RecordDistribution && req.AgentID != "" {
			if err := s.recordDistribution(result.SkillID, ipc.DistributeTarget{
				ID: req.AgentID, Name: req.AgentID, Path: agentRoot,
			}, source, "link"); err != nil {
				return result, ipc.Wrap(ipc.CodeDB, "记录 Agent 分发失败", err)
			}
		}
		result.Slug = slug
		result.Action = "updated"
		return result, nil
	}

	meta, err := fsx.ReadSkill(source)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeParse, "读取 Agent 技能失败", err)
	}
	if meta.Slug != slug {
		return result, ipc.NewError(ipc.CodeInvalidArg, "技能 slug 与目录名不一致")
	}

	if err := os.MkdirAll(s.paths.Skills, 0o755); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "创建技能库目录失败", err)
	}
	tmp := filepath.Join(s.paths.Skills, fmt.Sprintf(".import-%s-%d", slug, time.Now().UnixNano()))
	if err := fsx.CopyDir(source, tmp); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "复制技能失败", err)
	}
	defer os.RemoveAll(tmp)

	var backup string
	if exists {
		var err error
		backup, err = s.moveSkillToTrash(dest, slug)
		if err != nil {
			return result, ipc.Wrap(ipc.CodeIO, "备份旧副本失败", err)
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		if backup != "" {
			_ = moveDir(backup, dest)
		}
		return result, ipc.Wrap(ipc.CodeIO, "写回技能库失败", err)
	}

	if mode == "link" && !fsx.IsLinkTo(source, dest) {
		if err := replaceWithLibraryLink(source, dest, cfg.LinkMode); err != nil {
			return result, ipc.Wrap(ipc.CodeIO, "技能已复制，但替换为链接失败", err)
		}
	}

	if _, err := s.ScanSkills(); err != nil {
		return result, err
	}
	if err := s.conn.QueryRow("SELECT id FROM skills WHERE slug = ?", slug).Scan(&result.SkillID); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "技能已复制但索引失败", err)
	}
	if req.RecordDistribution && req.AgentID != "" {
		actualMode := "copy"
		if fsx.IsLinkTo(source, dest) {
			actualMode = "link"
		}
		if err := s.recordDistribution(result.SkillID, ipc.DistributeTarget{
			ID: req.AgentID, Name: req.AgentID, Path: agentRoot,
		}, source, actualMode); err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "技能已导入，但记录 Agent 分发失败", err)
		}
	}
	result.Slug = slug
	result.Action = "imported"
	if req.Update {
		result.Action = "updated"
	}
	return result, nil
}

// replaceWithLibraryLink 删除 Agent 里的原目录，换成指向技能库目录的链接。
// 链接创建失败时把库里的副本复制回原位置，避免原技能丢失。
func replaceWithLibraryLink(source, dest, linkMode string) error {
	if _, err := os.Lstat(source); err != nil {
		return err
	}
	// 先整体改名到同目录的临时位置，避免删除到一半后链接失败导致原技能丢失。
	backup := source + fmt.Sprintf(".import-old-%d", time.Now().UnixNano())
	if err := os.Rename(source, backup); err != nil {
		return fmt.Errorf("暂时移走原技能失败: %w", err)
	}
	if err := fsx.LinkDir(dest, source, linkMode); err != nil {
		_ = os.Remove(source)
		if restoreErr := moveDir(backup, source); restoreErr != nil {
			return fmt.Errorf("link failed: %w; restore failed: %v", err, restoreErr)
		}
		return err
	}
	// 原目录可能本身是 junction；RemoveAll 会穿过去删掉它指向的真实内容。
	if err := removeAgentSkillPath(backup); err != nil {
		return fmt.Errorf("链接已建立，但清理旧目录失败: %w", err)
	}
	return nil
}
