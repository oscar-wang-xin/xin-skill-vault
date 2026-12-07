package vault

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// PickArchive 打开文件选择器，返回本地 zip 路径；取消返回空字符串。
func (s *Service) PickArchive() (string, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("选择技能压缩包").
		AddFilter("Zip 压缩包", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "无法打开文件选择器", err)
	}
	return path, nil
}

// sameUpstreamSkill 判断库里这个 slug 的技能是否和即将安装的同源。
//
// 同源的含义是仓库一致：同一仓库重复安装要报「已在库中」，
// 不同仓库（或用户手写的本地技能）才走加后缀的分支。
func sameUpstreamSkill(conn *sql.DB, slug, incomingURL string) bool {
	if conn == nil {
		return false
	}
	var repo, source string
	if err := conn.QueryRow(
		"SELECT COALESCE(source_repo,''), COALESCE(source,'') FROM skills WHERE slug = ?", slug,
	).Scan(&repo, &source); err != nil {
		return false
	}
	incoming := parseUpstreamURL(incomingURL)

	// 两条都有仓库信息时才比仓库。
	if strings.TrimSpace(repo) != "" && !incoming.Site && incoming.Repo != "" {
		return strings.EqualFold(repo, incoming.Repo)
	}
	// 缺少上游信息时退回 source 标记：库里也是市场装的，就当同源重复安装。
	return source == "market"
}

// withSourceSuffix 给撞名的市场技能加来源后缀，如 research 与 research_skills.sh。
//
// 只认得出处的来源才加后缀：skills.sh 用固定标记，GitHub 用 owner-repo。
// 推不出来源时返回空串，调用方保持原名并照常报冲突——宁可不装，
// 也不要凭空造一个看不出出处的名字。
func withSourceSuffix(slug, sourceURL string) string {
	value := strings.TrimSpace(sourceURL)
	if value == "" {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil {
		return ""
	}
	suffix := ""
	switch strings.ToLower(u.Hostname()) {
	case "skills.sh", "www.skills.sh":
		suffix = "skills.sh"
	case "github.com":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 1 && parts[0] != "" {
			suffix = parts[0]
		}
	default:
		return ""
	}
	if suffix == "" {
		return ""
	}
	// 目录名只用安全字符，避免把奇怪的 host 片段带进路径。
	suffix = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '.' || r == '-' || r == '_':
			return r
		default:
			return '-'
		}
	}, suffix)
	return slug + "_" + suffix
}

// InstallArchive 从本地 ZIP 安装技能。安装只写技能库，不写任何 Agent / 项目。
func (s *Service) InstallArchive(req ipc.InstallArchiveRequest) (ipc.InstallResult, error) {
	s.beginOp()
	defer s.endOp()
	result := ipc.InstallResult{}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.ArchivePath == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "缺少安装包路径")
	}
	slug := strings.TrimSpace(req.Slug)
	if slug != "" && (slug == "." || slug == ".." || filepath.Base(slug) != slug) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "非法技能 slug")
	}

	tmpRoot, err := os.MkdirTemp(filepath.Join(s.paths.AppDir, "cache"), "install-*")
	if err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "创建临时目录失败", err)
	}
	defer os.RemoveAll(tmpRoot)

	extracted := filepath.Join(tmpRoot, "extract")
	zipResult, err := fsx.ExtractZip(req.ArchivePath, extracted, fsx.DefaultZipLimits)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeZipUnsafe, "安装包校验失败", err)
	}
	root, err := findSkillRoot(extracted)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeParse, "安装包里没有 SKILL.md", err)
	}
	meta, err := fsx.ReadSkill(root)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeParse, "技能元数据不合法", err)
	}
	if slug == "" {
		slug = meta.Slug
	}
	if slug == "" || filepath.Base(slug) != slug {
		return result, ipc.NewError(ipc.CodeInvalidArg, "无法确定技能 slug")
	}

	target := filepath.Join(s.paths.Skills, slug)
	if _, err := os.Lstat(target); err == nil && !req.Update {
		// 同名但不同源的技能：由用户决定覆盖还是并存，不自作主张。
		// 同源重复安装仍是纯粹的重复，直接拒掉。
		if req.Source == "market" && !sameUpstreamSkill(s.conn, slug, req.SourceURL) {
			suffixed := withSourceSuffix(slug, req.SourceURL)
			switch req.Resolve {
			case "suffix":
				if suffixed == "" {
					return result, ipc.NewError(ipc.CodeInvalidArg, "无法从来源推导后缀名")
				}
				if _, err := os.Lstat(filepath.Join(s.paths.Skills, suffixed)); err == nil {
					return result, ipc.NewError(ipc.CodeConflict, "技能已在库中："+suffixed)
				}
				slug = suffixed
				target = filepath.Join(s.paths.Skills, slug)
			case "overwrite":
				// 继续走下面的备份 + 覆盖流程
			default:
				conflict := ipc.NewError(ipc.CodeConflict, "技能库中已有同名技能："+slug)
				// Detail 带出建议的并存名字，前端直接用它做按钮文案。
				conflict.Detail = suffixed
				return result, conflict
			}
		}
	}
	if _, err := os.Lstat(target); err == nil {
		// 用户明确选了「覆盖」，就不必再问一遍来源；否则按原规则只更新市场技能。
		overwriteByChoice := req.Resolve == "overwrite" && req.Source == "market"
		if !req.Update && !overwriteByChoice {
			return result, ipc.NewError(ipc.CodeConflict, "技能已在库中："+slug)
		}
		if !overwriteByChoice {
			var existingSource string
			if err := s.conn.QueryRow("SELECT source FROM skills WHERE slug = ?", slug).Scan(&existingSource); err != nil {
				return result, ipc.Wrap(ipc.CodeDB, "读取已安装技能失败", err)
			}
			if existingSource != "market" {
				return result, ipc.NewError(ipc.CodePermission, "只能更新市场安装的技能")
			}
		}
		backup, err := s.moveSkillToTrash(target, slug)
		if err != nil {
			return result, ipc.Wrap(ipc.CodeIO, "备份旧版本失败", err)
		}
		result.Backup = backup
	} else if !os.IsNotExist(err) {
		return result, ipc.Wrap(ipc.CodeIO, "检查目标失败", err)
	}

	if err := os.MkdirAll(s.paths.Skills, 0o755); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "创建技能库失败", err)
	}
	if err := moveDir(root, target); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "写入技能库失败", err)
	}

	if _, err := s.ScanSkills(); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "安装后索引失败", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = meta.Name
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		version = meta.Version
	}
	source := strings.TrimSpace(req.Source)
	if source != "import" && source != "manual" {
		source = "market"
	}
	if _, err := s.conn.Exec(`
UPDATE skills SET source = ?, source_url = ?, version = ?, name = ?, updated_at = ?
WHERE slug = ?`, source, req.SourceURL, version, name, now, slug); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "写入市场来源失败", err)
	}

	result.SkillID = "sk_" + slug
	result.Slug = slug
	result.Name = name
	result.Version = version
	result.Files = zipResult.Files
	result.Bytes = zipResult.Bytes
	s.audit("install", result.SkillID, "", fmt.Sprintf("slug=%s source=%s", slug, source))
	return result, nil
}

// UninstallSkill 卸载市场安装的技能：先解除所有分发，再移到回收站，最后删索引。
// 只允许 source=market 的技能，避免误删用户已有技能。
func (s *Service) UninstallSkill(skillID string) (ipc.UninstallResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.UninstallResult{Errors: []ipc.ScanError{}}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var source string
	if err := s.conn.QueryRow("SELECT source FROM skills WHERE id = ?", skillID).Scan(&source); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ipc.UninstallResult{Errors: []ipc.ScanError{}}, ipc.NewError(ipc.CodeNotFound, "技能不存在")
		}
		return ipc.UninstallResult{Errors: []ipc.ScanError{}}, ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	if source != "market" {
		return ipc.UninstallResult{Errors: []ipc.ScanError{}}, ipc.NewError(ipc.CodePermission, "只能卸载市场安装的技能")
	}
	return s.deleteSkill(skillID, "uninstall")
}

// DeleteSkill 从技能库删除任意技能；技能库副本进入回收站，分发关系一并解除。
func (s *Service) DeleteSkill(skillID string) (ipc.UninstallResult, error) {
	s.beginOp()
	defer s.endOp()
	return s.deleteSkill(skillID, "delete")
}

func (s *Service) deleteSkill(skillID, auditKind string) (ipc.UninstallResult, error) {
	result := ipc.UninstallResult{Errors: []ipc.ScanError{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var slug, path string
	err := s.conn.QueryRow("SELECT slug, path FROM skills WHERE id = ?", skillID).Scan(&slug, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ipc.NewError(ipc.CodeNotFound, "技能不存在")
	}
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取技能失败", err)
	}
	if !within(s.paths.Skills, path) || filepath.Clean(path) == filepath.Clean(s.paths.Skills) {
		return result, ipc.NewError(ipc.CodePermission, "技能路径不在技能库内")
	}
	removedLinks, err := s.detachSkillDistributionsTracked(skillID)
	if err != nil {
		result.Errors = append(result.Errors, ipc.ScanError{Path: skillID, Message: err.Error()})
		return result, nil
	}
	result.RemovedLinks = removedLinks
	if _, err := os.Lstat(path); err == nil {
		if _, err := s.moveSkillToTrash(path, slug); err != nil {
			return result, ipc.Wrap(ipc.CodeIO, "移动到回收站失败", err)
		}
	} else if !os.IsNotExist(err) {
		return result, ipc.Wrap(ipc.CodeIO, "检查技能目录失败", err)
	}
	if _, err := s.conn.Exec("DELETE FROM skills WHERE id = ?", skillID); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "删除技能记录失败", err)
	}
	result.Removed++
	s.audit(auditKind, skillID, "", fmt.Sprintf("slug=%s", slug))
	return result, nil
}

func findSkillRoot(root string) (string, error) {
	var found string
	var foundDepth int
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		depth := len(strings.Split(rel, string(os.PathSeparator)))
		if found == "" || depth < foundDepth {
			found = path
			foundDepth = depth
		}
		return filepath.SkipDir
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("no SKILL.md found")
	}
	return found, nil
}

func moveDir(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("destination exists: %s", dst)
	} else if !os.IsNotExist(err) {
		return err
	}
	// 跨盘 fallback：先复制再删源。
	// src 可能是 junction / symlink，RemoveAll 会穿过去删掉真实内容，
	// 这类情况必须在复制后只摘掉挂载点。
	srcIsLink := isLinkPath(src)
	removeSrc := func() error {
		if srcIsLink {
			return os.Remove(src)
		}
		return os.RemoveAll(src)
	}
	if err := fsx.CopyDir(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	if err := removeSrc(); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return nil
}
