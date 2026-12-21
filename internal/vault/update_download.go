package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	// 没有校验值就根本不下载：下载完再「跳过校验」等于整条更新链零校验，
	// 只要发布的元数据缺了 SHA256SUMS 资产，任何被替换的二进制都会被执行。
	if expected == "" && checksumURL == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "缺少更新包校验值，已拒绝下载")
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
	if expected == "" {
		// 两个来源都没给出校验值：宁可失败，也不落盘一个没校验过的安装包。
		return result, ipc.NewError(ipc.CodeDownload, "缺少更新包校验值，已拒绝保存")
	}
	if !strings.EqualFold(expected, actual) {
		return result, ipc.NewError(ipc.CodeDownload, "更新包校验失败：SHA-256 不匹配")
	}
	dest := filepath.Join(dir, name)
	_ = os.Remove(dest)
	if err := os.Rename(partName, dest); err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "保存更新包失败", err)
	}
	// 校验记录跟安装包一起落盘：RunUpdate 执行前要按它复核一遍，
	// 防止「下载完到运行前」这段窗口里文件被替换。
	if err := writeUpdateSidecar(dest, updateSidecar{Name: name, SHA256: actual}); err != nil {
		_ = os.Remove(dest)
		return result, ipc.Wrap(ipc.CodeIO, "写入更新包校验记录失败", err)
	}
	result = ipc.DownloadedUpdate{Path: dest, Name: name, Size: size}
	emitUpdateProgress("ready", size, size)
	return result, nil
}

// updateSidecar 是下载时记下的校验记录，跟安装包放同一个目录。
type updateSidecar struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

func updateSidecarPath(packagePath string) string { return packagePath + ".sha256" }

func writeUpdateSidecar(packagePath string, record updateSidecar) error {
	return writeJSONCache(updateSidecarPath(packagePath), record)
}

// readUpdateSidecar 读校验记录；文件不存在或内容不合法都算失败。
func readUpdateSidecar(packagePath string) (updateSidecar, error) {
	var record updateSidecar
	raw, err := os.ReadFile(updateSidecarPath(packagePath))
	if err != nil {
		return record, err
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		return record, err
	}
	if record.Name == "" || normalizeSHA256(record.SHA256) == "" {
		return record, fmt.Errorf("校验记录不完整")
	}
	return record, nil
}

// hashFileSHA256 计算整个文件的 SHA-256，用于运行安装包前的复核。
func hashFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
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
	// 复核下载时记下的哈希：路径合法只保证「在更新目录里」，
	// 不保证这个文件还是当初校验过的那个。
	record, err := readUpdateSidecar(raw)
	if err != nil {
		return ipc.Wrap(ipc.CodePermission, "更新包缺少校验记录，请重新下载", err)
	}
	if record.Name != filepath.Base(raw) {
		return ipc.NewError(ipc.CodePermission, "更新包校验记录与文件名不匹配，已拒绝运行")
	}
	sum, err := hashFileSHA256(raw)
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "读取更新包失败", err)
	}
	if !strings.EqualFold(sum, record.SHA256) {
		return ipc.NewError(ipc.CodePermission, "更新包已被改动，校验失败，已拒绝运行")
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
	install, err := updateInstallCommand(packagePath)
	if err != nil {
		return "", err
	}
	restart, err := batchSafePath(current)
	if err != nil {
		return "", err
	}
	script := buildUpdateScript(install, restart, os.Getpid(), updateWaitSeconds)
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

// updateWaitSeconds 是脚本等旧进程退出的上限：超时后照样继续安装，
// 不能让用户永远卡在等待里。
const updateWaitSeconds = 60

// updateInstallCommand 拼出静默安装命令；路径先过 batchSafePath。
func updateInstallCommand(packagePath string) (string, error) {
	safe, err := batchSafePath(packagePath)
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(packagePath)
	if strings.HasSuffix(lower, ".msi") {
		return fmt.Sprintf(`start "" /wait msiexec /i "%s" /qn`, safe), nil
	}
	return fmt.Sprintf(`start "" /wait "%s" /S`, safe), nil
}

// batchSafePath 把路径处理成能安全写进 .cmd 脚本的形式。
//
// `%` 在批处理里是变量前缀，写成 `%%` 才是字面量；`!`（延迟展开）、双引号与
// 换行没有可靠的字面写法，直接拒绝——宁可报错，也不要生成一个会装错东西的脚本。
func batchSafePath(path string) (string, error) {
	if path == "" {
		return "", ipc.NewError(ipc.CodeInvalidArg, "更新路径为空")
	}
	if strings.ContainsAny(path, "!\r\n\"") {
		return "", ipc.NewError(ipc.CodeInvalidArg, "路径含有无法写进更新脚本的字符")
	}
	return strings.ReplaceAll(path, "%", "%%"), nil
}

// buildUpdateScript 拼出「等旧进程退出 → 静默安装 → 重启应用 → 自删」的批处理。
//
// 等的是当前进程的 PID，而不是固定睡几秒：旧进程还占着数据库与文件锁时
// 就开始覆盖安装会把更新装坏；旧进程退得快时固定睡眠又让用户白等。
func buildUpdateScript(install, restart string, pid, waitSeconds int) string {
	var b strings.Builder
	b.WriteString("@echo off\r\n")
	b.WriteString("setlocal enabledelayedexpansion\r\n")
	fmt.Fprintf(&b, "set \"oldpid=%d\"\r\n", pid)
	b.WriteString("set /a spins=0\r\n")
	b.WriteString(":waitold\r\n")
	// tasklist 的 CSV 输出里 PID 是独立的引号字段，用 ,PID, 精确匹配，
	// 否则 PID 123 会命中 12345 这种前缀相同的进程。
	b.WriteString("tasklist /FI \"PID eq !oldpid!\" /NH /FO CSV 2>nul | " +
		"findstr /R /C:\",!oldpid!,\" >nul\r\n")
	b.WriteString("if errorlevel 1 goto apply\r\n")
	fmt.Fprintf(&b, "if !spins! GEQ %d goto apply\r\n", waitSeconds)
	b.WriteString("set /a spins+=1\r\n")
	b.WriteString("timeout /t 1 /nobreak >nul\r\n")
	b.WriteString("goto waitold\r\n")
	b.WriteString(":apply\r\n")
	b.WriteString(install + "\r\n")
	fmt.Fprintf(&b, "start \"\" \"%s\"\r\n", restart)
	b.WriteString("del \"%~f0\"\r\n")
	return b.String()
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
	client := &http.Client{
		Timeout: 15 * time.Second,
		// 校验文件也会被重定向，逐跳校验与下载安装包同一套规则：
		// 否则可以把它引到明文地址上，再喂一个「看起来对」的哈希。
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("重定向次数过多")
			}
			if !isUpdateURL(req.URL.String()) {
				return fmt.Errorf("重定向到了不安全的校验文件地址")
			}
			return nil
		},
	}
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
