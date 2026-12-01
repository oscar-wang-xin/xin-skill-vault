package vault

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const maxSkillsShArchiveBytes = 200 << 20

var skillsShRepoPattern = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

// InstallSkillsSh 从 skills.sh 的 source（owner/repo）下载仓库归档，找到 skillID 对应的目录后安装。
func (s *Service) InstallSkillsSh(req ipc.SkillsShInstallRequest) (ipc.InstallResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	source := strings.TrimSpace(req.Source)
	skillID := strings.TrimSpace(req.SkillID)
	if !skillsShRepoPattern.MatchString(source) || skillID == "" || strings.ContainsAny(skillID, `/\`) {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeInvalidArg, "skills.sh 来源或技能 ID 不合法")
	}
	branch, err := githubDefaultBranch(source)
	if err != nil || strings.TrimSpace(branch) == "" {
		branch = "main"
	}
	tmpRoot, err := os.MkdirTemp(filepath.Join(s.paths.AppDir, "cache"), "skillssh-*")
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建临时目录失败", err)
	}
	defer os.RemoveAll(tmpRoot)
	archivePath := filepath.Join(tmpRoot, "repo.zip")
	branches := []string{branch}
	if branch != "master" {
		branches = append(branches, "master")
	}
	var downloadErr error
	for _, name := range branches {
		if err := downloadFile(githubCodeloadBase+source+"/zip/refs/heads/"+url.PathEscape(name), archivePath); err == nil {
			downloadErr = nil
			break
		} else {
			downloadErr = err
		}
	}
	if downloadErr != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeDownload, "下载 GitHub 归档失败", downloadErr)
	}
	extractDir := filepath.Join(tmpRoot, "repo")
	if _, err := fsx.ExtractZipSkipSymlinks(archivePath, extractDir, fsx.DefaultZipLimits); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeZipUnsafe, "解压 GitHub 归档失败", err)
	}
	skillDir, err := findNamedSkillDir(extractDir, skillID)
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeNotFound, "仓库里找不到技能目录", err)
	}
	bundle := filepath.Join(tmpRoot, "skill.zip")
	if err := zipDir(skillDir, bundle); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "打包技能目录失败", err)
	}
	homepage := "https://skills.sh/" + source + "/" + skillID
	return s.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: bundle,
		Slug:        skillID,
		Name:        strings.TrimSpace(req.Name),
		Version:     strings.TrimSpace(req.Version),
		SourceURL:   homepage,
		Source:      "market",
		Update:      req.Update,
	})
}

func githubDefaultBranch(source string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+source, nil)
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
	client := &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if next.URL.Scheme != "http" && next.URL.Scheme != "https" {
				return fmt.Errorf("redirect to unsupported scheme")
			}
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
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
	file, err := os.Create(dest)
	if err != nil {
		return err
	}
	written, err := io.Copy(file, io.LimitReader(resp.Body, maxSkillsShArchiveBytes+1))
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if written > maxSkillsShArchiveBytes {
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
