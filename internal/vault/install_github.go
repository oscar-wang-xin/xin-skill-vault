package vault

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

var githubNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// 测试时可替换为本地 codeload 服务。
var githubCodeloadBase = "https://codeload.github.com/"

type githubSkillRef struct {
	Source  string
	Branch  string
	Subpath string
}

// parseGitHubSkillURL 识别 GitHub 仓库、tree 目录、blob/SKILL.md 和 raw 地址。
// 返回 isGitHub=false 表示不是 GitHub 页面地址，交给 ZIP 下载流程处理。
func parseGitHubSkillURL(raw string) (ref githubSkillRef, isGitHub bool, err error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ref, false, nil
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ref, false, nil
	}
	host := strings.ToLower(parsed.Hostname())
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")

	switch host {
	case "github.com", "www.github.com":
		if len(parts) < 2 {
			return ref, true, fmt.Errorf("GitHub 地址缺少 owner/repo")
		}
		owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
		if !githubNamePattern.MatchString(owner) || !githubNamePattern.MatchString(repo) || repo == "" {
			return ref, true, fmt.Errorf("GitHub 地址里的 owner/repo 不合法")
		}
		ref.Source = owner + "/" + repo
		if len(parts) == 2 {
			return ref, true, nil
		}

		kind := parts[2]
		if kind == "archive" || kind == "zipball" || kind == "releases" {
			// 这些路径本身是归档/发布页，继续走普通 ZIP 下载。
			return githubSkillRef{}, false, nil
		}
		if kind != "tree" && kind != "blob" {
			return ref, true, fmt.Errorf("无法识别 GitHub 地址，请使用仓库或技能目录地址")
		}
		if len(parts) < 4 {
			return ref, true, fmt.Errorf("GitHub 地址缺少分支名")
		}
		ref.Branch = parts[3]
		if len(parts) > 4 {
			ref.Subpath = strings.Join(parts[4:], "/")
		}
		if kind == "blob" {
			base := path.Base(ref.Subpath)
			if strings.EqualFold(base, "SKILL.md") {
				ref.Subpath = path.Dir(ref.Subpath)
			} else {
				return ref, true, fmt.Errorf("请使用技能目录或 SKILL.md 的 GitHub 地址")
			}
		}
		return ref, true, nil

	case "raw.githubusercontent.com":
		if len(parts) < 4 {
			return ref, true, fmt.Errorf("GitHub raw 地址缺少 owner/repo/分支/路径")
		}
		owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
		if !githubNamePattern.MatchString(owner) || !githubNamePattern.MatchString(repo) || repo == "" {
			return ref, true, fmt.Errorf("GitHub raw 地址里的 owner/repo 不合法")
		}
		ref.Source = owner + "/" + repo
		ref.Branch = parts[2]
		ref.Subpath = strings.Join(parts[3:], "/")
		if strings.EqualFold(path.Base(ref.Subpath), "SKILL.md") {
			ref.Subpath = path.Dir(ref.Subpath)
		}
		return ref, true, nil
	default:
		return ref, false, nil
	}
}

// installGitHubURL 下载 GitHub 仓库归档，定位技能目录后打包交给 InstallArchive。
func (s *Service) installGitHubURL(req ipc.InstallURLRequest, ref githubSkillRef) (ipc.InstallResult, error) {
	if s.conn == nil {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	branch := strings.TrimSpace(ref.Branch)
	fallbackBranches := false
	if branch == "" {
		fallbackBranches = true
		if detected, err := githubDefaultBranch(ref.Source); err == nil && strings.TrimSpace(detected) != "" {
			branch = strings.TrimSpace(detected)
		} else {
			branch = "main"
		}
	}

	tmpRoot, err := os.MkdirTemp(filepath.Join(s.paths.AppDir, "cache"), "url-*")
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建临时目录失败", err)
	}
	defer os.RemoveAll(tmpRoot)

	archivePath := filepath.Join(tmpRoot, "repo.zip")
	branches := []string{branch}
	if fallbackBranches && branch != "master" {
		branches = append(branches, "master")
	}
	var downloadErr error
	for _, name := range branches {
		endpoint := githubCodeloadBase + ref.Source + "/zip/refs/heads/" + url.PathEscape(name)
		if err := downloadFile(endpoint, archivePath); err == nil {
			downloadErr = nil
			break
		} else {
			downloadErr = err
		}
	}
	if downloadErr != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeDownload, "下载 GitHub 仓库失败", downloadErr)
	}

	extractDir := filepath.Join(tmpRoot, "repo")
	// 归档是整个仓库：大仓库轻松过万条目。已知子路径时只解压那一棵子树，
	// 否则会触发 fsx 的条目上限。
	limits := fsx.DefaultZipLimits
	if sub := strings.Trim(ref.Subpath, "/"); sub != "" {
		limits.Contains = "/" + filepath.ToSlash(sub) + "/"
	}
	res, err := fsx.ExtractZipSkipSymlinks(archivePath, extractDir, limits)
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeZipUnsafe, "解压 GitHub 仓库失败", err)
	}
	if res.Files == 0 && limits.Contains != "" {
		// 子路径没命中任何条目：退回全量解压，让后面的查找自己报错。
		if _, fullErr := fsx.ExtractZipSkipSymlinks(archivePath, extractDir, fsx.DefaultZipLimits); fullErr != nil {
			return ipc.InstallResult{}, ipc.Wrap(ipc.CodeZipUnsafe, "解压 GitHub 仓库失败", fullErr)
		}
	}
	repoRoot := extractDir
	if entries, err := os.ReadDir(extractDir); err == nil && len(entries) == 1 && entries[0].IsDir() {
		repoRoot = filepath.Join(extractDir, entries[0].Name())
	}
	skillDir, err := findSkillInRepo(repoRoot, ref.Subpath)
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeNotFound, "仓库里没有可安装的 Skill", err)
	}

	bundle := filepath.Join(tmpRoot, "skill.zip")
	if err := zipDir(skillDir, bundle); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "打包技能目录失败", err)
	}
	sourceURL := strings.TrimSpace(req.SourceURL)
	if sourceURL == "" {
		sourceURL = strings.TrimSpace(req.URL)
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" {
		if skillDir == repoRoot {
			parts := strings.Split(ref.Source, "/")
			slug = parts[len(parts)-1]
		} else {
			slug = filepath.Base(skillDir)
		}
	}
	return s.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: bundle,
		Slug:        slug,
		Name:        strings.TrimSpace(req.Name),
		Version:     strings.TrimSpace(req.Version),
		SourceURL:   sourceURL,
		Source:      "market",
		Update:      req.Update,
		Resolve:     req.Resolve,
	})
}

// findSkillInRepo 按 GitHub 子路径定位技能目录；没有子路径时要求仓库里恰好一个技能。
func findSkillInRepo(repoRoot, subpath string) (string, error) {
	subpath = strings.TrimSpace(strings.Trim(subpath, "/"))
	if subpath != "" && subpath != "." {
		clean := path.Clean(subpath)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return "", fmt.Errorf("技能目录路径不合法")
		}
		candidate := filepath.Join(repoRoot, filepath.FromSlash(clean))
		info, err := os.Stat(candidate)
		if err != nil {
			return "", fmt.Errorf("地址里的目录不存在：%s", clean)
		}
		if !info.IsDir() {
			candidate = filepath.Dir(candidate)
		}
		if hasSkillFile(candidate) {
			return candidate, nil
		}
		return "", fmt.Errorf("目录里没有 SKILL.md：%s", clean)
	}

	if hasSkillFile(repoRoot) {
		return repoRoot, nil
	}
	dirs, err := findSkillDirs(repoRoot)
	if err != nil {
		return "", err
	}
	switch len(dirs) {
	case 0:
		return "", fmt.Errorf("仓库里没有 SKILL.md")
	case 1:
		return dirs[0], nil
	default:
		names := make([]string, 0, 3)
		for _, dir := range dirs {
			rel, _ := filepath.Rel(repoRoot, dir)
			names = append(names, filepath.ToSlash(rel))
			if len(names) == 3 {
				break
			}
		}
		return "", fmt.Errorf("仓库里找到 %d 个技能（%s），请填写具体技能目录的网址",
			len(dirs), strings.Join(names, "、"))
	}
}

func hasSkillFile(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil && !info.IsDir()
}

func findSkillDirs(root string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if hasSkillFile(current) {
			dirs = append(dirs, current)
			return filepath.SkipDir
		}
		return nil
	})
	return dirs, err
}
