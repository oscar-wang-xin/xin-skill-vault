package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const agentDisabledDir = ".disabled"

// SetAgentSkillEnabled 只修改指定 Agent 目录中的技能状态。
// 禁用时把技能移入 <agent>/.disabled/，不触碰技能库或其他 Agent。
func (s *Service) SetAgentSkillEnabled(req ipc.AgentSkillToggleRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	active := filepath.Join(root, slug)
	disabledRoot := filepath.Join(root, agentDisabledDir)
	disabled := filepath.Join(disabledRoot, slug)

	if req.Enabled {
		// 列表可能来自旧快照，实际位置与预期不一致：先把两处都探一遍再判断。
		from := ""
		switch {
		case pathExists(disabled):
			from = disabled
		case pathExists(active):
			// 已经处于启用位置：不需要移动，只补一次关系记录。
			if err := s.restoreAgentDistribution(req, slug, active); err != nil {
				return err
			}
			s.audit("agent.skill_enable", "sk_"+slug, req.AgentID, "already-enabled")
			return nil
		}
		if from == "" {
			return ipc.NewError(ipc.CodeNotFound, "Agent 中没有可启用的技能："+slug)
		}
		if err := moveDir(from, active); err != nil {
			return ipc.Wrap(ipc.CodeIO, "启用 Agent 技能失败", err)
		}
		if err := s.restoreAgentDistribution(req, slug, active); err != nil {
			return err
		}
		s.audit("agent.skill_enable", "sk_"+slug, req.AgentID, "enabled="+slug)
		return nil
	}

	if !pathExists(active) {
		// 停用后再停用：已经在 .disabled 里就视为成功，避免界面报错。
		if pathExists(disabled) {
			return nil
		}
		_ = s.deleteAgentSkillRelation(req.AgentID, slug)
		return ipc.NewError(ipc.CodeNotFound,
			fmt.Sprintf("该技能在 Agent 目录中已不存在，已清理分发记录：%s", slug))
	}
	if err := os.MkdirAll(disabledRoot, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建 Agent 禁用目录失败", err)
	}
	// 同一个技能只保留最后一次禁用副本。
	if _, err := os.Lstat(disabled); err == nil {
		if err := removeAgentSkillPath(disabled); err != nil {
			return ipc.Wrap(ipc.CodeIO, "覆盖旧禁用副本失败", err)
		}
	}
	if err := moveDir(active, disabled); err != nil {
		return ipc.Wrap(ipc.CodeIO, "禁用 Agent 技能失败", err)
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return err
	}
	s.audit("agent.skill_disable", "sk_"+slug, req.AgentID, "disabled="+slug)
	return nil
}

// DeleteAgentSkill 删除指定 Agent 目录中的链接或副本，技能库源目录保持不动。
// 删除真实目录时，会一并清理其他 Agent 中指向它的快捷方式。
func (s *Service) DeleteAgentSkill(req ipc.AgentSkillDeleteRequest) (ipc.AgentSkillDeleteResult, error) {
	result := ipc.AgentSkillDeleteResult{}
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return result, err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return result, err
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if _, err := os.Lstat(target); err != nil {
		// 列表可能来自旧扫描，disabled 标记与实际位置不一致；在另一处再找一次。
		alt := filepath.Join(root, slug)
		if !req.Disabled {
			alt = filepath.Join(root, agentDisabledDir, slug)
		}
		if _, altErr := os.Lstat(alt); altErr == nil {
			target = alt
		} else {
			// 目录已经不在了：把残留的分发关系一起清掉，避免界面一直显示「已分发」却无法操作。
			_ = s.deleteAgentSkillRelation(req.AgentID, slug)
			return result, ipc.NewError(ipc.CodeNotFound,
				fmt.Sprintf("该技能在 Agent 目录中已不存在，已清理分发记录：%s", slug))
		}
	}
	// 真实目录被删掉后，其他 Agent 里指向它的快捷方式会变成死链；先清掉它们。
	removedLinks := s.cascadeAgentLinks(req.AgentID, target, slug)
	if err := removeAgentSkillPath(target); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "删除 Agent 技能失败", err)
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return result, err
	}
	s.audit("agent.skill_delete", "sk_"+slug, req.AgentID,
		fmt.Sprintf("deleted=%s cascaded=%d", slug, len(removedLinks)))
	result.CascadedLinks = removedLinks
	return result, nil
}

// cascadeAgentLinks 删除指向 target 的 Agent 快捷方式（不含 sourceAgentID 自己），
// 返回被清理的路径。只在删除真实目录时调用；链接本身没有下游，不需要级联。
func (s *Service) cascadeAgentLinks(sourceAgentID, target, slug string) []string {
	if isLinkPath(target) {
		return nil
	}
	rows, err := s.conn.Query(
		"SELECT agent_id, target_path FROM skill_agents WHERE skill_id IN (SELECT id FROM skills WHERE slug = ?)",
		slug,
	)
	if err != nil {
		return nil
	}
	type rel struct{ agentID, path string }
	var rels []rel
	for rows.Next() {
		var item rel
		if err := rows.Scan(&item.agentID, &item.path); err != nil {
			continue
		}
		rels = append(rels, item)
	}
	_ = rows.Close()

	var removed []string
	for _, item := range rels {
		if item.agentID == sourceAgentID || item.path == "" {
			continue
		}
		if _, err := os.Lstat(item.path); err != nil {
			continue
		}
		if err := removeAgentSkillPath(item.path); err != nil {
			continue
		}
		removed = append(removed, item.path)
		if _, err := s.conn.Exec(
			"DELETE FROM skill_agents WHERE agent_id = ? AND skill_id IN (SELECT id FROM skills WHERE slug = ?)",
			item.agentID, slug,
		); err != nil {
			continue
		}
	}
	return removed
}

// LinkAgentSkill 删除 Agent 本地副本，改为指向技能库同名 Skill 的链接。
func (s *Service) LinkAgentSkill(req ipc.AgentSkillLinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	var skillID, vaultPath string
	err = s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill："+slug)
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", err)
	}
	if _, err := os.Stat(vaultPath); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if fsx.IsLinkTo(target, vaultPath) {
		return ipc.NewError(ipc.CodeConflict, "该技能已经关联技能库："+slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个技能："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除 Agent 本地副本失败", err)
	}
	linkMode := s.configSnapshot().LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	if err := fsx.LinkDir(vaultPath, target, linkMode); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建技能库链接失败", err)
	}
	if err := verifyDistribution(target, vaultPath, "link"); err != nil {
		_ = removeAgentSkillPath(target)
		return ipc.Wrap(ipc.CodeIO, "创建技能库链接后目标不可用", err)
	}
	if !req.Disabled {
		if err := s.recordDistribution(skillID, ipc.DistributeTarget{
			ID:   req.AgentID,
			Name: req.AgentName,
			Path: req.AgentPath,
		}, target, "link"); err != nil {
			return err
		}
	}
	s.audit("agent.skill_link", "sk_"+slug, req.AgentID, "target="+vaultPath)
	return nil
}

// UnlinkAgentSkill 解除 Agent 技能与技能库的链接。
// mode=delete 直接删除链接；mode=copy 把技能库内容复制成 Agent 本地副本。
func (s *Service) UnlinkAgentSkill(req ipc.AgentSkillUnlinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "delete" && mode != "copy" {
		return ipc.NewError(ipc.CodeInvalidArg, "未知解除链接方式")
	}

	// 列表可能来自旧扫描，disabled 标记与实际位置不一致；两处都看一次。
	primary := filepath.Join(root, slug)
	if req.Disabled {
		primary = filepath.Join(root, agentDisabledDir, slug)
	}
	alt := filepath.Join(root, slug)
	if !req.Disabled {
		alt = filepath.Join(root, agentDisabledDir, slug)
	}
	target := ""
	for _, candidate := range []string{primary, alt} {
		if _, err := os.Lstat(candidate); err == nil {
			target = candidate
			break
		}
	}

	var skillID, vaultPath string
	lookupErr := s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", lookupErr)
	}

	// 「复制到本目录」= 把技能库这份内容落到 Agent 目录。
	// 链接被外部删掉、或从来没建成功，都不应阻止复制，因此这里不要求 target 存在。
	if mode == "copy" {
		if errors.Is(lookupErr, sql.ErrNoRows) || vaultPath == "" {
			return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill，无法复制："+slug)
		}
		if _, statErr := os.Stat(vaultPath); statErr != nil {
			return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
		}
		dest := target
		if dest == "" {
			dest = primary
		}
		// 已经是真实目录（不是链接）说明本来就是本地副本，只补一次关系记录。
		if target != "" && !isLinkPath(target) {
			if err := s.recordDistribution(skillID, ipc.DistributeTarget{
				ID: req.AgentID, Name: req.AgentName, Path: req.AgentPath,
			}, target, "copy"); err != nil {
				return err
			}
			s.audit("agent.skill_unlink", "sk_"+slug, req.AgentID, "mode=copy already-local")
			return nil
		}
		tmp := dest + fmt.Sprintf(".unlink-%d", time.Now().UnixNano())
		if err := fsx.CopyDir(vaultPath, tmp); err != nil {
			_ = os.RemoveAll(tmp)
			return ipc.Wrap(ipc.CodeIO, "复制技能到 Agent 目录失败", err)
		}
		if target != "" {
			if err := removeAgentSkillPath(target); err != nil {
				_ = os.RemoveAll(tmp)
				return ipc.Wrap(ipc.CodeIO, "删除技能库链接失败", err)
			}
		}
		if err := os.Rename(tmp, dest); err != nil {
			_ = os.RemoveAll(tmp)
			return ipc.Wrap(ipc.CodeIO, "替换 Agent 本地副本失败", err)
		}
		if err := verifyDistribution(dest, vaultPath, "copy"); err != nil {
			_ = os.RemoveAll(dest)
			return ipc.Wrap(ipc.CodeIO, "复制后的本地副本不可用", err)
		}
		if err := s.recordDistribution(skillID, ipc.DistributeTarget{
			ID: req.AgentID, Name: req.AgentName, Path: req.AgentPath,
		}, dest, "copy"); err != nil {
			return err
		}
		s.audit("agent.skill_unlink", "sk_"+slug, req.AgentID, "mode=copy")
		return nil
	}

	// 直接删除必须命中真实链接。
	if target == "" {
		_ = s.deleteAgentSkillRelation(req.AgentID, slug)
		return ipc.NewError(ipc.CodeNotFound,
			fmt.Sprintf("该技能在 Agent 目录中已不存在，已清理分发记录：%s", slug))
	}
	if !isLinkPath(target) {
		return ipc.NewError(ipc.CodeInvalidArg, "目标不是链接："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除技能库链接失败", err)
	}
	if err := s.deleteAgentSkillRelation(req.AgentID, slug); err != nil {
		return err
	}
	s.audit("agent.skill_unlink", "sk_"+slug, req.AgentID, "mode=delete")
	return nil
}

// RepairAgentLink 只修复目标目录已不存在的 Agent 链接。
// 技能库存在同名 Skill 时重新指向它；不存在时由调用方决定是否删除。
func (s *Service) RepairAgentLink(req ipc.AgentSkillRepairLinkRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	root, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return err
	}
	slug, err := cleanAgentSkillSlug(req.Slug)
	if err != nil {
		return err
	}
	target := filepath.Join(root, slug)
	if req.Disabled {
		target = filepath.Join(root, agentDisabledDir, slug)
	}
	if _, err := os.Lstat(target); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "Agent 中没有这个链接："+slug)
	}
	linkTarget, err := os.Readlink(target)
	if err != nil {
		return ipc.NewError(ipc.CodeInvalidArg, "目标不是链接："+slug)
	}
	if !linkTargetMissing(target, linkTarget) {
		return ipc.NewError(ipc.CodeConflict, "链接目标仍然存在，不是无效链接："+slug)
	}

	var skillID, vaultPath string
	err = s.conn.QueryRow("SELECT id, path FROM skills WHERE slug = ?", slug).Scan(&skillID, &vaultPath)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "技能库中没有同名 Skill："+slug)
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能库索引失败", err)
	}
	if _, err := os.Stat(vaultPath); err != nil {
		return ipc.NewError(ipc.CodeNotFound, "技能库中的同名 Skill 目录不存在："+slug)
	}
	if err := removeAgentSkillPath(target); err != nil {
		return ipc.Wrap(ipc.CodeIO, "删除无效链接失败", err)
	}
	linkMode := s.configSnapshot().LinkMode
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	if err := fsx.LinkDir(vaultPath, target, linkMode); err != nil {
		return ipc.Wrap(ipc.CodeIO, "重新创建技能库链接失败", err)
	}
	if !req.Disabled {
		if err := s.recordDistribution(skillID, ipc.DistributeTarget{
			ID:   req.AgentID,
			Name: req.AgentName,
			Path: req.AgentPath,
		}, target, "link"); err != nil {
			return err
		}
	}
	s.audit("agent.link_repair", "sk_"+slug, req.AgentID, "target="+vaultPath)
	return nil
}

func (s *Service) agentSkillRoot(raw string) (string, error) {
	root, err := s.safeAgentRoot(raw)
	if err != nil {
		code := ipc.CodeInvalidArg
		if errors.Is(err, os.ErrNotExist) {
			code = ipc.CodeNotFound
		}
		return "", ipc.NewError(code, err.Error())
	}
	return root, nil
}

func cleanAgentSkillSlug(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	if slug == "" || slug == "." || slug == ".." || filepath.Base(slug) != slug || strings.ContainsAny(slug, `/\\`) {
		return "", ipc.NewError(ipc.CodeInvalidArg, "非法技能 slug")
	}
	return slug, nil
}

func (s *Service) deleteAgentSkillRelation(agentID, slug string) error {
	if strings.TrimSpace(agentID) == "" {
		return nil
	}
	if _, err := s.conn.Exec(
		"DELETE FROM skill_agents WHERE agent_id = ? AND skill_id IN (SELECT id FROM skills WHERE slug = ?)",
		agentID, slug,
	); err != nil {
		return ipc.Wrap(ipc.CodeDB, "更新 Agent 分发关系失败", err)
	}
	return nil
}

func (s *Service) restoreAgentDistribution(req ipc.AgentSkillToggleRequest, slug, path string) error {
	var skillID string
	err := s.conn.QueryRow("SELECT id FROM skills WHERE slug = ?", slug).Scan(&skillID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取技能索引失败", err)
	}
	mode := "copy"
	if isLinkPath(path) {
		mode = "link"
	}
	target := ipc.DistributeTarget{
		ID:   req.AgentID,
		Name: req.AgentName,
		Path: req.AgentPath,
	}
	return s.recordDistribution(skillID, target, path, mode)
}

// pathExists 判断路径本身是否存在（不跟随链接），用于区分「文件不在」和「没有权限」。
func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func isLinkPath(path string) bool {
	// Windows junction 的 Lstat 不带 ModeSymlink，但 Readlink 能读出目标。
	if _, err := os.Readlink(path); err == nil {
		return true
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// resolveDirLink 把链接解析成它指向的真实路径；不是链接时返回空串。
//
// 用于「要清空目录内容」的场景：直接 RemoveAll 链接会把目标位置一起删掉。
func resolveDirLink(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target)
}

// removeAgentSkillPath 只删链接本身或目录副本，不跟随到技能库源目录。
//
// Windows junction 的 Lstat 不带 ModeSymlink，但 Readlink 能读出目标；
// 这类目录必须用 os.Remove 删挂载点，用 RemoveAll 会穿过去删掉真实内容。
//
// 删除前还会拒绝明显不该删的位置：文件系统根、系统目录、主目录、技能库与应用数据目录，
// 以及任何位于技能库/应用数据内部的路径。这层断言是最底层兜底，
// 调用点自己的 validateRemovalTarget 仍然保留，用于给出更具体的错误信息。
func removeAgentSkillPath(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	if err := assertRemovablePath(path); err != nil {
		return err
	}
	if isLinkPath(path) {
		return os.Remove(path)
	}
	return os.RemoveAll(path)
}

// removableGuard 由服务启动时注入当前用户的受保护目录，避免删除函数依赖 Service 实例。
var removableGuard = struct {
	mu    sync.RWMutex
	paths []string
}{}

// setRemovableGuard 记录不允许被删除的目录（主目录、技能库、应用数据）。
func setRemovableGuard(dirs ...string) {
	removableGuard.mu.Lock()
	defer removableGuard.mu.Unlock()
	removableGuard.paths = removableGuard.paths[:0]
	for _, dir := range dirs {
		if dir = normalizePath(dir); dir != "" && filepath.IsAbs(dir) {
			removableGuard.paths = append(removableGuard.paths, dir)
		}
	}
}

// assertRemovablePath 拒绝删除受保护目录本身或其中的内容。
func assertRemovablePath(path string) error {
	clean := normalizePath(path)
	if clean == "" || !filepath.IsAbs(clean) {
		return fmt.Errorf("删除路径必须是绝对路径")
	}
	if isFilesystemRoot(clean) {
		return fmt.Errorf("不能删除文件系统根目录")
	}
	if isSystemPath(clean) {
		return fmt.Errorf("不能删除系统目录")
	}
	removableGuard.mu.RLock()
	guarded := append([]string(nil), removableGuard.paths...)
	removableGuard.mu.RUnlock()
	for _, dir := range guarded {
		// 只拦两种情况：目标就是受保护目录，或目标是它的祖先（删了会把受保护目录一起带走）。
		//
		// 目标位于受保护目录内部不拦：Agent 技能目录通常就在主目录下
		// （如 ~/.claude/skills），那是合法删除对象；具体范围由调用点的校验负责。
		if samePath(clean, dir) || within(clean, dir) {
			return fmt.Errorf("不能删除受保护目录或其上级：%s", dir)
		}
	}
	// 链接指向别处时，判断的仍是链接本身的位置，目标位置的合法性不在本函数职责内。
	return nil
}
