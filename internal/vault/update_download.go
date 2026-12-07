package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/version"
)

const maxUpdateSize = 200 << 20

func isUpdateURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return true
	case "http":
		host := strings.ToLower(parsed.Hostname())
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		return false
	}
}

// DownloadUpdate 把更新安装包下载到应用数据目录，调用方再决定是否运行。
func (s *Service) DownloadUpdate(req ipc.DownloadUpdateRequest) (ipc.DownloadedUpdate, error) {
	s.beginOp()
	defer s.endOp()
	var result ipc.DownloadedUpdate
	raw := strings.TrimSpace(req.URL)
	if !isUpdateURL(raw) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "更新地址必须使用 HTTPS（本机测试地址除外）")
	}
	name := safeUpdateName(req.Name)
	if name == "" {
		name = safeUpdateName(filepath.Base(strings.Split(raw, "?")[0]))
	}
	if name == "" || !isUpdatePackage(name) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "更新包必须是 exe 或 msi")
	}
	checksumURL := strings.TrimSpace(req.ChecksumURL)
	if checksumURL != "" && !isUpdateURL(checksumURL) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "校验文件地址必须使用 HTTPS（本机测试地址除外）")
	}
	expected := normalizeSHA256(req.SHA256)
	if strings.TrimSpace(req.SHA256) != "" && expected == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "更新包 SHA-256 格式不正确")
	}
	dir := filepath.Join(s.paths.AppDir, "updates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "创建更新目录失败", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeInvalidArg, "创建下载请求失败", err)
	}
	request.Header.Set("User-Agent", "XinSkillVault/"+version.AppVersion)
	client := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("重定向次数过多")
			}
			if !isUpdateURL(req.URL.String()) {
				return fmt.Errorf("重定向到了不安全的更新地址")
			}
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDownload, "下载更新失败", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("下载更新失败：HTTP %d", response.StatusCode))
	}
	if response.ContentLength > maxUpdateSize {
		return result, ipc.NewError(ipc.CodeDownload, "更新包超过 200 MB，已拒绝")
	}

	part, err := os.CreateTemp(dir, ".update-*.part")
	if err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "创建临时更新文件失败", err)
	}
	partName := part.Name()
	defer os.Remove(partName)
	emitUpdateProgress("downloading", 0, response.ContentLength)
	digest := sha256.New()
	writer := &updateProgressWriter{
		writer: io.MultiWriter(part, digest),
		total:  response.ContentLength,
		onUpdate: func(done, total int64) {
			emitUpdateProgress("downloading", done, total)
		},
	}
	size, copyErr := io.Copy(writer, io.LimitReader(response.Body, maxUpdateSize+1))
	closeErr := part.Close()
	if copyErr != nil {
		return result, ipc.Wrap(ipc.CodeDownload, "写入更新文件失败", copyErr)
	}
	if closeErr != nil {
		return result, ipc.Wrap(ipc.CodeIO, "关闭更新文件失败", closeErr)
	}
	if size > maxUpdateSize {
		return result, ipc.NewError(ipc.CodeDownload, "更新包超过 200 MB，已拒绝")
	}
	actual := hex.EncodeToString(digest.Sum(nil))
	if expected == "" && checksumURL != "" {
		expected, err = fetchUpdateChecksum(ctx, checksumURL, name)
		if err != nil {
			return result, ipc.Wrap(ipc.CodeDownload, "读取更新校验文件失败", err)
		}
	}
	if expected != "" && !strings.EqualFold(expected, actual) {
		return result, ipc.NewError(ipc.CodeDownload, "更新包校验失败：SHA-256 不匹配")
	}
	dest := filepath.Join(dir, name)
	_ = os.Remove(dest)
	if err := os.Rename(partName, dest); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "保存更新包失败", err)
	}
	result = ipc.DownloadedUpdate{Path: dest, Name: name, Size: size}
	emitUpdateProgress("ready", size, size)
	return result, nil
}

// RunUpdate 运行已下载的安装包；只接受应用更新目录内的 exe/msi。
func (s *Service) RunUpdate(path string) error {
	s.beginOp()
	defer s.endOp()
	raw := filepath.Clean(strings.TrimSpace(path))
	dir := filepath.Clean(filepath.Join(s.paths.AppDir, "updates"))
	rel, err := filepath.Rel(dir, raw)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ipc.NewError(ipc.CodeInvalidArg, "更新包路径不在更新目录内")
	}
	if !isUpdatePackage(raw) {
		return ipc.NewError(ipc.CodeInvalidArg, "只允许运行 exe 或 msi 更新包")
	}
	if _, err := os.Stat(raw); err != nil {
		return ipc.Wrap(ipc.CodeIO, "更新包不存在", err)
	}
	if runtime.GOOS != "windows" {
		return ipc.NewError(ipc.CodeUnsupported, "当前平台不支持运行安装包")
	}
	script, err := writeUpdateScript(raw)
	if err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe", "/c", script)
	if err := cmd.Start(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "启动安装包失败", err)
	}
	// 安装完成后由脚本重新启动应用；当前进程退出以释放数据库和文件锁。
	s.quitting.Store(true)
	if app := application.Get(); app != nil {
		go app.Quit()
	}
	return nil
}

type updateProgressWriter struct {
	writer   io.Writer
	total    int64
	done     int64
	lastSent time.Time
	onUpdate func(done, total int64)
}

func (w *updateProgressWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.done += int64(n)
	now := time.Now()
	if now.Sub(w.lastSent) >= 120*time.Millisecond {
		w.lastSent = now
		w.onUpdate(w.done, w.total)
	}
	return n, err
}

func emitUpdateProgress(phase string, done, total int64) {
	app := application.Get()
	if app == nil {
		return
	}
	percent := 0.0
	if total > 0 {
		percent = float64(done) * 100 / float64(total)
	}
	app.Event.Emit("update:progress", ipc.UpdateProgress{
		Phase:      phase,
		Downloaded: done,
		Total:      total,
		Percent:    percent,
		Speed:      0,
	})
}

// writeUpdateScript 生成一个等待安装完成后重启当前应用的批处理脚本。
func writeUpdateScript(packagePath string) (string, error) {
	current, err := os.Executable()
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "无法定位当前程序", err)
	}
	lower := strings.ToLower(packagePath)
	var install string
	if strings.HasSuffix(lower, ".msi") {
		install = fmt.Sprintf(`start "" /wait msiexec /i "%s" /qn`, packagePath)
	} else {
		install = fmt.Sprintf(`start "" /wait "%s" /S`, packagePath)
	}
	script := fmt.Sprintf("@echo off\r\ntimeout /t 2 /nobreak >nul\r\n%s\r\nstart \"\" \"%s\"\r\ndel \"%%~f0\"\r\n", install, current)
	file, err := os.CreateTemp(filepath.Dir(packagePath), ".apply-update-*.cmd")
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "创建更新脚本失败", err)
	}
	name := file.Name()
	if _, err := file.WriteString(script); err != nil {
		file.Close()
		os.Remove(name)
		return "", ipc.Wrap(ipc.CodeIO, "写入更新脚本失败", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(name)
		return "", ipc.Wrap(ipc.CodeIO, "关闭更新脚本失败", err)
	}
	return name, nil
}

func normalizeSHA256(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if len(value) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(value); err != nil {
		return ""
	}
	return value
}

func fetchUpdateChecksum(ctx context.Context, checksumURL, assetName string) (string, error) {
	if !isUpdateURL(checksumURL) {
		return "", fmt.Errorf("unsupported checksum URL")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "XinSkillVault/"+version.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("checksum HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		// GNU sha256sum 的二进制模式会在文件名前加 `*`。
		if filepath.Base(strings.TrimPrefix(fields[1], "*")) != assetName {
			continue
		}
		if digest := normalizeSHA256(fields[0]); digest != "" {
			return digest, nil
		}
	}
	return "", fmt.Errorf("no checksum for %s", assetName)
}

func safeUpdateName(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, "\\", "/")
	raw = filepath.Base(raw)
	raw = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			return r
		}
		return -1
	}, raw)
	return strings.Trim(raw, ".-")
}

func isUpdatePackage(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".msi")
}
