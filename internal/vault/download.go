package vault

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
)

const maxDownloadBytes = 200 << 20

// InstallFromURL 下载 ZIP 后复用 InstallArchive。只允许 HTTPS，本机测试地址可用 HTTP；
// 重定向同样按这条规则校验，避免 HTTPS 被降级。
func (s *Service) InstallFromURL(req ipc.InstallURLRequest) (ipc.InstallResult, error) {
	s.beginOp()
	defer s.endOp()
	if strings.TrimSpace(req.URL) == "" {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeInvalidArg, "缺少下载地址")
	}
	if !isUpdateURL(req.URL) {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeInvalidArg, "只支持 HTTPS 下载地址（本机测试地址除外）")
	}
	if ref, isGitHub, parseErr := parseGitHubSkillURL(req.URL); parseErr != nil {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeInvalidArg, parseErr.Error())
	} else if isGitHub {
		return s.installGitHubURL(req, ref)
	}

	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if !isUpdateURL(next.URL.String()) {
				return fmt.Errorf("redirect to an unsupported URL")
			}
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	resp, err := client.Get(req.URL)
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeDownload, "下载失败", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("下载失败：HTTP %d", resp.StatusCode))
	}

	dir := filepath.Join(s.paths.AppDir, "cache", "downloads")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建下载目录失败", err)
	}
	tmp, err := os.CreateTemp(dir, "market-*.zip")
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建临时文件失败", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	written, err := io.Copy(tmp, io.LimitReader(resp.Body, maxDownloadBytes+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeDownload, "写入下载文件失败", err)
	}
	if written > maxDownloadBytes {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeDownload, "安装包超过 200 MB")
	}

	result, err := s.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: tmpPath,
		Slug:        req.Slug,
		Name:        req.Name,
		Version:     req.Version,
		SourceURL:   req.SourceURL,
		Update:      req.Update,
		Resolve:     req.Resolve,
	})
	if err != nil {
		return result, err
	}
	return result, nil
}
