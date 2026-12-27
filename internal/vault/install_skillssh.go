package vault

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const maxSkillsShArchiveBytes = 200 << 20

// 仓库地址必须是 owner/repo，两段都不许以点开头（挡掉 ../x 与 .hidden）、
// 也不许以点结尾（挡掉 Windows 上会被截断的 "a." 这类名字）。
var skillsShRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*/[A-Za-z0-9][\w.-]*$`)

// safeSkillDirName 判断技能 ID 能否安全地当作技能库下的目录名。
//
// 规则：非空、不含路径分隔符、不是 "." 或 ".."、不以点开头（隐藏目录），
// 且不含 Windows 不允许出现在文件名里的字符。
func safeSkillDirName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return false
	}
	if strings.ContainsAny(name, `/\:<>"|?*`) {
		return false
	}
	for _, r := range name {
		if r < 0x20 {
			return false
		}
	}
	return true
}

// zipWrapperName 是 codeload 归档的顶层包装目录名。
//
// 按分支下载时是 <repo>-<branch>（如 skills-main），按提交下载时是
// <repo>-<sha>。这里按仓库名与分支拼出来判断，比猜目录名可靠：
// 仓库里恰好有个叫 skills 的目录时不会被误当成包装层。
func zipWrapperName(repo, branch string) string {
	repo = strings.TrimSpace(repo)
	if idx := strings.LastIndexByte(repo, '/'); idx >= 0 {
		repo = repo[idx+1:]
	}
	if strings.TrimSpace(repo) == "" {
		return ""
	}
	if branch = strings.TrimSpace(branch); branch == "" {
		return ""
	}
	return repo + "-" + branch
}

// InstallSkillsSh 从 skills.sh 的 source（owner/repo）下载仓库归档，找到 skillID 对应的目录后安装。
func (s *Service) InstallSkillsSh(req ipc.SkillsShInstallRequest) (ipc.InstallResult, error) {
	s.beginOp()
	defer s.endOp()
	// 阶段日志用于定位「更新中」卡住的具体步骤；不记录本机绝对路径与凭据。
	startedAt := time.Now()
	pathLog := ""
	if req.Path != nil {
		pathLog = *req.Path
	}
	baseLog := func() []any {
		return []any{
			"update", req.Update, "repo", strings.TrimSpace(req.Source),
			"skill", strings.TrimSpace(req.SkillID), "path", pathLog,
			"elapsed_ms", time.Since(startedAt).Milliseconds(),
		}
	}
	logStage := func(stage string, extra ...any) {
		slog.Info("skills-sh progress", append(append([]any{"stage", stage}, baseLog()...), extra...)...)
	}
	logFail := func(stage string, err error, extra ...any) {
		slog.Warn("skills-sh failed", append(append([]any{"stage", stage}, append(baseLog(), "error", sanitizeLogText(fmt.Sprint(err)))...), extra...)...)
	}
	logStage("start")
	if s.conn == nil {
		err := ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
		logFail("vault_not_ready", err)
		return ipc.InstallResult{}, err
	}
	source := strings.TrimSpace(req.Source)
	skillID := strings.TrimSpace(req.SkillID)
	// skillID 会成为技能库里的目录名：除了分隔符，还要挡掉 "." 与 ".."，
	// 以及以点开头的隐藏名，否则会写到库外或生成看不见的目录。
	if !skillsShRepoPattern.MatchString(source) || !safeSkillDirName(skillID) {
		err := ipc.NewError(ipc.CodeInvalidArg, "skills.sh 来源或技能 ID 不合法")
		logFail("invalid_args", err)
		return ipc.InstallResult{}, err
	}
	// 更新流程会带上技能记录里的仓库路径：空串表示仓库根，其余是子目录。
	// 未带路径（首次安装）时仍按 skillID 在归档里找目录。
	pathGiven := req.Path != nil
	skillPath := ""
	if pathGiven {
		normalized, pathErr := normalizeRepoPath(*req.Path)
		if pathErr != nil {
			err := ipc.NewError(ipc.CodeInvalidArg, "技能目录路径不合法")
			logFail("invalid_path", err, "path_err", pathErr)
			return ipc.InstallResult{}, err
		}
		skillPath = normalized
	}
	branch, err := githubDefaultBranch(source)
	if err != nil || strings.TrimSpace(branch) == "" {
		logStage("branch_fallback", "branch_err", err, "branch", "main")
		branch = "main"
	} else {
		logStage("branch_resolved", "branch", branch)
	}
	tmpRoot, err := os.MkdirTemp(filepath.Join(s.paths.AppDir, "cache"), "skillssh-*")
	if err != nil {
		err = ipc.Wrap(ipc.CodeIO, "创建临时目录失败", err)
		logFail("temp_dir", err)
		return ipc.InstallResult{}, err
	}
	defer os.RemoveAll(tmpRoot)
	archivePath := filepath.Join(tmpRoot, "repo.zip")
	branches := []string{branch}
	if branch != "master" {
		branches = append(branches, "master")
	}
	var downloadErr error
	usedBranch := branches[0]
	for _, name := range branches {
		logStage("download_start", "branch", name)
		if err := downloadFile(githubCodeloadBase+source+"/zip/refs/heads/"+url.PathEscape(name), archivePath); err == nil {
			downloadErr = nil
			usedBranch = name
			logStage("download_done", "branch", name)
			break
		} else {
			downloadErr = err
			logFail("download", err, "branch", name)
		}
	}
	if downloadErr != nil {
		err = ipc.Wrap(ipc.CodeDownload, "下载 GitHub 归档失败", downloadErr)
		logFail("download_exhausted", err)
		return ipc.InstallResult{}, err
	}
	extractDir := filepath.Join(tmpRoot, "repo")
	// 归档是整个仓库。按技能目录名过滤，只解压名字对得上的条目：
	// 大仓库（如带一堆示例与资源）动辄上万条，全解会撞上 fsx 的条目上限。
	limits := fsx.DefaultZipLimits
	switch {
	case pathGiven && skillPath != "":
		limits.Contains = "/" + skillPath + "/"
	case !pathGiven:
		if id := strings.TrimSpace(skillID); id != "" {
			limits.Contains = "/" + id + "/"
		}
	}
	logStage("extract_start", "contains", limits.Contains)
	res, err := fsx.ExtractZipSkipSymlinks(archivePath, extractDir, limits)
	if err != nil {
		err = ipc.Wrap(ipc.CodeZipUnsafe, "解压 GitHub 归档失败", err)
		logFail("extract", err)
		return ipc.InstallResult{}, err
	}
	if res.Files == 0 {
		// 技能目录名和条目 id 对不上（仓库自带前缀之类）：退回全量解压。
		logStage("extract_fallback_full")
		if _, fullErr := fsx.ExtractZipSkipSymlinks(archivePath, extractDir, fsx.DefaultZipLimits); fullErr != nil {
			err = ipc.Wrap(ipc.CodeZipUnsafe, "解压 GitHub 归档失败", fullErr)
			logFail("extract_full", err)
			return ipc.InstallResult{}, err
		}
	}
	logStage("extract_done", "files", res.Files)
	skillDir, err := locateSkillsShDir(extractDir, source, usedBranch, skillPath, pathGiven, skillID)
	if err != nil {
		err = ipc.Wrap(ipc.CodeNotFound, "仓库里找不到技能目录", err)
		logFail("locate_dir", err)
		return ipc.InstallResult{}, err
	}
	logStage("dir_located", "branch", usedBranch)
	bundle := filepath.Join(tmpRoot, "skill.zip")
	if err := zipDir(skillDir, bundle); err != nil {
		err = ipc.Wrap(ipc.CodeIO, "打包技能目录失败", err)
		logFail("zip_skill", err)
		return ipc.InstallResult{}, err
	}
	homepage := "https://skills.sh/" + source + "/" + skillID
	logStage("install_archive_start")
	result, err := s.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: bundle,
		Slug:        skillID,
		Name:        strings.TrimSpace(req.Name),
		Version:     strings.TrimSpace(req.Version),
		SourceURL:   homepage,
		Source:      "market",
		Update:      req.Update,
		Resolve:     req.Resolve,
	})
	if err != nil {
		logFail("install_archive", err)
		return result, err
	}
	// 记下技能在仓库里的目录和当前提交，之后判断更新时只查这一个目录。
	wrapper := zipWrapperName(source, usedBranch)
	s.recordUpstream(result.SkillID, source, repoRelativePath(extractDir, skillDir, wrapper), usedBranch)
	logStage("finished", "skill_id", result.SkillID, "files", result.Files)
	return result, nil
}

// repoRelativePath 把解压后的目录转成仓库里的相对路径（GitHub commits API 的 path 参数）。
//
// codeload 打出的 zip 顶层多一层包装目录，名字由仓库名与分支拼成。
// 只有顶层与预期名字一致时才剥掉，否则保持原样——仓库里真有个同名目录时不会误伤。
func repoRelativePath(root, dir, wrapper string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return ""
	}
	parts := strings.Split(rel, "/")
	if wrapper != "" && parts[0] == wrapper {
		parts = parts[1:]
	}
	return strings.Join(parts, "/")
}

// locateSkillsShDir 确定归档里要安装的技能目录。
//
// 更新时调用方带着技能记录里的仓库路径（pathGiven），按路径直接取，不再靠目录名
// 或 SKILL.md 的 name 去猜：整仓安装的条目 slug 是仓库名，常常与 name 对不上。
// 没带路径（新装）时保持旧行为，按 skillID 找目录；找不到再看仓库根目录本身
// 是不是技能（仓库根带 SKILL.md 的整仓技能）。
func locateSkillsShDir(extractDir, source, branch, skillPath string, pathGiven bool, skillID string) (string, error) {
	root := repoTarballRoot(extractDir, source, branch)
	if pathGiven {
		if skillPath == "" {
			if hasSkillFile(root) {
				return root, nil
			}
			return "", fmt.Errorf("仓库根目录没有 SKILL.md")
		}
		dir := filepath.Join(root, filepath.FromSlash(skillPath))
		if hasSkillFile(dir) {
			return dir, nil
		}
		return "", fmt.Errorf("目录 %q 里没有 SKILL.md", skillPath)
	}
	dir, err := findNamedSkillDir(extractDir, skillID)
	if err == nil {
		return dir, nil
	}
	if hasSkillFile(root) {
		return root, nil
	}
	return "", err
}

// repoTarballRoot 返回解压后的仓库根目录：剥掉 codeload 归档的顶层包装目录。
func repoTarballRoot(extractDir, source, branch string) string {
	if wrapper := zipWrapperName(source, branch); wrapper != "" {
		candidate := filepath.Join(extractDir, wrapper)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	// 包装名与预期不符（按提交下载等）时，顶层只有一个目录就认它。
	if entries, err := os.ReadDir(extractDir); err == nil && len(entries) == 1 && entries[0].IsDir() {
		return filepath.Join(extractDir, entries[0].Name())
	}
	return extractDir
}

// normalizeRepoPath 规范化技能在仓库里的相对路径；空串与 "." 都表示仓库根。
func normalizeRepoPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.Trim(s, "/")
	if s == "" || s == "." {
		return "", nil
	}
	if s == ".." || strings.HasPrefix(s, "../") || strings.Contains(s, "/../") || strings.HasSuffix(s, "/..") {
		return "", fmt.Errorf("路径不能包含 ..")
	}
	clean := path.Clean(s)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("路径不合法")
	}
	return clean, nil
}

// recordUpstream 把上游定位写回技能记录；查不到提交时只存仓库与目录。
func (s *Service) recordUpstream(skillID, repo, path, ref string) {
	if s.conn == nil || strings.TrimSpace(skillID) == "" {
		return
	}
	commit := probeUpstreamCommit(repo, path, ref)
	_, err := s.conn.Exec(
		"UPDATE skills SET source_repo = ?, source_path = ?, source_commit = ? WHERE id = ?",
		normalizeRepo(repo), strings.Trim(path, "/"), commit, skillID,
	)
	if err != nil {
		s.audit("market", skillID, "", "记录上游提交失败: "+err.Error())
	}
}

func githubDefaultBranch(source string) (string, error) {
	if apiGate.blocked(time.Now()) {
		return "", fmt.Errorf("github api quota exhausted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+"/repos/"+source, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "xin-skill-vault")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	apiGate.observe(resp, time.Now())
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("github returned HTTP %d", resp.StatusCode)
	}
	var meta struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&meta); err != nil {
		return "", err
	}
	if strings.TrimSpace(meta.DefaultBranch) == "" {
		return "main", nil
	}
	return meta.DefaultBranch, nil
}

func downloadFile(endpoint, dest string) error {
	// 归档会被解包成技能、再分发给各个 Agent，所以下载这一段与更新链同一套
	// 规则：只允许 https（本机测试地址例外），重定向逐跳校验，避免被降级成
	// 明文后被中间人换掉内容。
	if !isUpdateURL(endpoint) {
		return fmt.Errorf("download URL must use https")
	}
	client := &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if !isUpdateURL(next.URL.String()) {
				return fmt.Errorf("redirect to insecure URL")
			}
			return nil
		},
	}
	resp, err := client.Get(endpoint)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	// 声明的大小就已经超限时不必开始写盘。
	if resp.ContentLength > maxSkillsShArchiveBytes {
		return fmt.Errorf("GitHub archive exceeds 200 MB")
	}
	// 归档属于用户数据，只给自己读写。
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	written, err := io.Copy(file, io.LimitReader(resp.Body, maxSkillsShArchiveBytes+1))
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dest)
		return err
	}
	if written > maxSkillsShArchiveBytes {
		_ = os.Remove(dest)
		return fmt.Errorf("GitHub archive exceeds 200 MB")
	}
	return nil
}

func findNamedSkillDir(root, skillID string) (string, error) {
	var found string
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
		meta, err := fsx.ReadSkill(path)
		if err == nil {
			if filepath.Base(path) == skillID || meta.Slug == skillID || strings.EqualFold(meta.Name, skillID) {
				found = path
				return filepath.SkipAll
			}
		}
		return filepath.SkipDir
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("技能 %q 不在仓库中", skillID)
	}
	return found, nil
}

func zipDir(src, dest string) error {
	file, err := os.Create(dest)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(file)
	ok := false
	defer func() {
		_ = zw.Close()
		_ = file.Close()
		if !ok {
			_ = os.Remove(dest)
		}
	}()
	err = filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		reader, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, reader)
		closeErr := reader.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	ok = true
	return file.Close()
}
