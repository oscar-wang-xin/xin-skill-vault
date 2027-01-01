package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// DetectAgents 只读探测一组 Agent 技能目录，供前端刷新「本机已安装」状态。
//
// Exists/IsDir/Writable 描述技能目录本身；Installed/Residual 与 GetAgentCatalog 共用
// agents.Installed / agents.Residual，避免「目录在但工具已删」被误判为已安装。
func (s *Service) DetectAgents(paths []string) []ipc.PathStatus {
	byPath := make(map[string]agents.CatalogEntry, len(agents.Entries))
	for _, entry := range agents.Entries {
		byPath[filepath.Clean(s.paths.ExpandPath(entry.Path))] = entry
	}
	finder := agents.NewBinFinder(s.paths.Home)

	out := make([]ipc.PathStatus, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		path := s.paths.ExpandPath(raw)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		status := ipc.PathStatus{Path: raw, Resolved: path}

		info, err := os.Stat(path)
		if err == nil {
			status.Exists = true
			status.IsDir = info.IsDir()
			// 只按目录判断；探测阶段不往用户目录写临时文件。
			status.Writable = info.IsDir()
		}

		probe, ok := byPath[filepath.Clean(path)]
		if !ok {
			probe = agents.CatalogEntry{Path: path}
		}
		probe.Path = path
		expand := func(string) string { return path }
		status.Installed = finder.Installed(probe, expand)
		status.Residual = finder.Residual(probe, expand, status.Installed)
		out = append(out, status)
	}
	return out
}

// Distribute 把技能以链接或复制方式写入 Agent 目录，并记录关系。
// 已存在且指向同一来源的链接会跳过；冲突目标不会覆盖。
func (s *Service) Distribute(req ipc.DistributeRequest) (ipc.DistributeResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	result := ipc.DistributeResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if len(req.SkillIDs) == 0 || len(req.Targets) == 0 {
		return result, ipc.NewError(ipc.CodeInvalidArg, "请选择技能和分发目标")
	}
	mode := req.Mode
	if mode != "link" && mode != "copy" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "未知的分发模式："+mode)
	}
	linkMode := req.LinkMode
	if linkMode == "" {
		linkMode = cfg.LinkMode
	}
	if linkMode != "symlink" {
		linkMode = "junction"
	}
	// 目标必须是绝对路径：相对路径会按进程工作目录解析，
	// 往安装目录里写出一批没人能找到的副本。
	// ~ 与 %APPDATA% 这类写法先展开，与扫描用的是同一套规则。
	for i := range req.Targets {
		trimmed := strings.TrimSpace(req.Targets[i].Path)
		expanded := s.paths.ExpandPath(trimmed)
		if expanded == "" || !filepath.IsAbs(expanded) {
			return result, ipc.NewError(ipc.CodeInvalidArg, "分发目标必须是绝对路径："+req.Targets[i].Path)
		}
		req.Targets[i].Path = filepath.Clean(expanded)
	}

outer:
	for _, skillID := range req.SkillIDs {
		var source, slug, name string
		var enabled int
		err := s.conn.QueryRow("SELECT path, slug, name, enabled FROM skills WHERE id = ?", skillID).Scan(&source, &slug, &name, &enabled)
		if errors.Is(err, sql.ErrNoRows) {
			result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: "技能不在技能库"})
			if cfg.BatchAbort {
				break outer
			}
			continue
		}
		if err != nil {
			return result, ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
		}
		if enabled == 0 {
			result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: "技能已停用，先启用再分发"})
			if cfg.BatchAbort {
				break outer
			}
			continue
		}
		source = filepath.Clean(source)
		if !within(s.paths.Skills, source) || source == filepath.Clean(s.paths.Skills) {
			result.Errors = append(result.Errors, ipc.ScanError{Path: source, Message: "技能路径不在技能库内"})
			continue
		}

		for _, target := range req.Targets {
			if target.ID == "" {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target.Name, Message: "目标缺少 id"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			dir := s.paths.ExpandPath(target.Path)
			if dir == "" {
				result.Errors = append(result.Errors, ipc.ScanError{Path: target.ID, Message: "目标目录为空"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			dir = filepath.Clean(dir)
			if filepath.Dir(dir) == dir || isSystemPath(dir) || samePath(dir, s.paths.Home) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dir, Message: "不能分发到系统目录、主目录或磁盘根目录"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			if within(s.paths.Skills, dir) || within(dir, s.paths.Skills) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dir, Message: "不能分发到技能库自身"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			if within(s.paths.AppDir, dir) || within(dir, s.paths.AppDir) {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dir, Message: "不能分发到应用数据目录"})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}

			dest := filepath.Join(dir, slug)
			created, actualMode, err := s.distributeOne(skillID, target, source, dest, mode, linkMode, req.Overwrite)
			if err != nil {
				result.Errors = append(result.Errors, ipc.ScanError{Path: dest, Message: err.Error()})
				if cfg.BatchAbort {
					break outer
				}
				continue
			}
			if created {
				result.Distributed++
				if mode == "link" && actualMode == "copy" {
					result.Fallback++
				}
			} else {
				result.Skipped++
			}
		}
	}
	s.audit("distribute", "", "", fmt.Sprintf("skills=%d targets=%d distributed=%d skipped=%d fallback=%d", len(req.SkillIDs), len(req.Targets), result.Distributed, result.Skipped, result.Fallback))
	return result, nil
}

func (s *Service) distributeOne(skillID string, target ipc.DistributeTarget, source, dest, mode, linkMode string, overwrite bool) (bool, string, error) {
	cfg := s.configSnapshot()
	exists := false
	if _, err := os.Lstat(dest); err == nil {
		exists = true
	} else if !os.IsNotExist(err) {
		return false, "", err
	}
	if exists && !overwrite {
		if mode == "link" && fsx.IsLinkTo(dest, source) {
			if target.Kind != "dir" {
				if err := s.recordDistribution(skillID, target, dest, "link"); err != nil {
					return false, "", err
				}
			}
			return false, "link", nil
		}
		switch cfg.ConflictBehavior {
		case "skip":
			return false, mode, nil
		case "overwrite":
			if err := s.backupExisting(dest, filepath.Base(dest)); err != nil {
				return false, "", err
			}
		default:
			return false, "", fmt.Errorf("目标已存在：%s", dest)
		}
	} else if exists && overwrite {
		// 用户确认覆盖/更新：旧副本（链接或复制）先进入回收站，再写入当前技能。
		if err := s.backupExisting(dest, filepath.Base(dest)); err != nil {
			return false, "", err
		}
	}

	actualMode, err := createDistribution(source, dest, mode, linkMode)
	if err != nil {
		return false, "", err
	}
	// 写完之后必须能在磁盘上真实看到：链接要能解析到来源，副本要能读到 SKILL.md。
	// 只靠 createDistribution 的返回值不足以证明目录存在（杀毒、同步盘、权限都可能让写入落空）。
	if err := verifyDistribution(dest, source, actualMode); err != nil {
		_ = removeAgentSkillPath(dest)
		return false, "", err
	}

	if target.Kind == "dir" {
		return true, actualMode, nil
	}
	if err := s.recordDistribution(skillID, target, dest, actualMode); err != nil {
		// 文件已经写入，但关系写不进去时尽量回滚新文件，避免留下孤儿副本。
		// junction / symlink 只能删链接本身，统一走 removeAgentSkillPath。
		_ = removeAgentSkillPath(dest)
		return false, "", err
	}
	return true, actualMode, nil
}

// verifyDistribution 确认分发真的落到了磁盘上。
// 链接要能解析回来源目录；副本要能读到 SKILL.md。校验失败时调用方会删掉半成品，
// 避免数据库里留下“看起来已分发、实际没有目录”的关系。
func verifyDistribution(dest, source, mode string) error {
	info, err := os.Stat(dest)
	if err != nil {
		return fmt.Errorf("分发后目标目录不存在：%w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("分发后目标不是目录：%s", dest)
	}
	if mode == "link" {
		link, linkErr := os.Readlink(dest)
		if linkErr != nil {
			return fmt.Errorf("分发后无法解析链接：%w", linkErr)
		}
		if !samePath(link, source) {
			return fmt.Errorf("链接指向错误目标：%s", link)
		}
		return nil
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		return fmt.Errorf("副本缺少 SKILL.md：%w", err)
	}
	return nil
}

func (s *Service) recordDistribution(skillID string, target ipc.DistributeTarget, dest, mode string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.conn.Begin()
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "开始分发事务失败", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)
ON CONFLICT(id) DO UPDATE SET path = excluded.path, detected = 1`,
		target.ID, target.Name, target.ID, target.Path)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "写入 Agent 失败", err)
	}
	_, err = tx.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(skill_id, agent_id) DO UPDATE SET
  mode = excluded.mode, target_path = excluded.target_path, installed_at = excluded.installed_at`,
		skillID, target.ID, mode, dest, now)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "写入分发关系失败", err)
	}
	if err := tx.Commit(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "提交分发事务失败", err)
	}
	return nil
}

func within(root, path string) bool {
	root = canonicalPath(root)
	path = canonicalPath(path)
	if root == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
		path = strings.ToLower(path)
	}
	return path == root || strings.HasPrefix(path, root+string(os.PathSeparator))
}

func (s *Service) backupExisting(path, slug string) error {
	trash := filepath.Join(s.paths.AppDir, "trash", fmt.Sprintf("%s-%d", slug, time.Now().UnixNano()))
	return moveDir(path, trash)
}

// createDistribution 创建目标文件，链接失败时回落复制。
func createDistribution(source, dest, mode, linkMode string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("创建目标目录：%w", err)
	}
	if mode == "copy" {
		if err := fsx.CopyDir(source, dest); err != nil {
			return "", fmt.Errorf("复制技能：%w", err)
		}
		return "copy", nil
	}
	if err := fsx.LinkDir(source, dest, linkMode); err != nil {
		// 链接不可用时退化为独立副本，避免分发整体失败。
		if err := fsx.CopyDir(source, dest); err != nil {
			return "", fmt.Errorf("创建链接失败，复制也失败：%w", err)
		}
		return "copy", nil
	}
	return "link", nil
}
