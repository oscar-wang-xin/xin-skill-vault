package vault

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/version"
)

// ExportBackup 让用户选择保存位置，并导出配置、数据库快照与提示词文件。
// 技能正文不进入备份包；技能库本身可以随时重新扫描。
func (s *Service) ExportBackup() (ipc.ExportResult, error) {
	s.beginOp()
	defer s.endOp()
	name := "xin-skill-vault-backup-" + time.Now().Format("20060102-150405") + ".zip"
	dest, err := application.Get().Dialog.SaveFile().
		SetMessage("导出 Xin Skill Vault 备份").
		SetFilename(name).
		AddFilter("Zip 压缩包", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return ipc.ExportResult{}, ipc.Wrap(ipc.CodeIO, "无法打开保存对话框", err)
	}
	if strings.TrimSpace(dest) == "" {
		return ipc.ExportResult{Canceled: true}, nil
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	if err := s.writeBackup(dest); err != nil {
		return ipc.ExportResult{}, err
	}
	return ipc.ExportResult{Path: dest}, nil
}

// ExportBackupToFolder 直接把备份写到已配置的外部目录，不弹保存框。
func (s *Service) ExportBackupToFolder(dir string) (ipc.ExportResult, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	raw := strings.TrimSpace(dir)
	if raw == "" {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodeInvalidArg, "请先选择外部备份目录")
	}
	dir = s.paths.ExpandPath(raw)
	if dir == "" {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodeInvalidArg, "外部备份目录无效")
	}
	if within(s.paths.AppDir, dir) || within(s.paths.Skills, dir) {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodePermission, "外部备份目录不能放在应用数据或技能库内")
	}
	// 备份会写进这个目录、并按保留份数删除里面的旧包；
	// 放在盘符根或系统目录下，既没有意义，也把清理范围摊到了不该碰的位置。
	if isFilesystemRoot(dir) || isSystemPath(dir) {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodePermission, "外部备份目录不能是系统目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ipc.ExportResult{}, ipc.Wrap(ipc.CodeIO, "无法创建外部备份目录", err)
	}
	dest := filepath.Join(dir, "xin-skill-vault-backup-"+time.Now().Format("20060102-150405")+".zip")
	if err := s.writeBackup(dest); err != nil {
		return ipc.ExportResult{}, err
	}
	s.pruneBackups(dir, cfg.BackupKeep)
	return ipc.ExportResult{Path: dest}, nil
}

// pruneBackups 只清理本程序的备份 zip，按文件名中的时间保留最新 keep 份。
func (s *Service) pruneBackups(dir string, keep int) int {
	if keep <= 0 {
		keep = 10
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	type backup struct {
		path string
		mod  time.Time
	}
	var files []backup
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "xin-skill-vault-backup-") || !strings.HasSuffix(strings.ToLower(entry.Name()), ".zip") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, backup{path: filepath.Join(dir, entry.Name()), mod: info.ModTime()})
	}
	if len(files) <= keep {
		return 0
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	removed := 0
	for _, file := range files[keep:] {
		if os.Remove(file.path) == nil {
			removed++
		}
	}
	return removed
}

// CleanupBackups 立即按保留份数清理外部备份目录。
func (s *Service) CleanupBackups() (int, error) {
	cfg := s.configSnapshot()
	s.beginOp()
	defer s.endOp()
	dir := s.paths.ExpandPath(strings.TrimSpace(cfg.BackupDir))
	if dir == "" {
		return 0, ipc.NewError(ipc.CodeInvalidArg, "先设置外部备份目录")
	}
	if within(s.paths.AppDir, dir) || within(s.paths.Skills, dir) {
		return 0, ipc.NewError(ipc.CodePermission, "外部备份目录不能放在应用数据或技能库内")
	}
	// 与导出保持同一套边界：清理会删文件，不该在任何系统目录上跑
	if isFilesystemRoot(dir) || isSystemPath(dir) {
		return 0, ipc.NewError(ipc.CodePermission, "外部备份目录不能是系统目录")
	}
	return s.pruneBackups(dir, cfg.BackupKeep), nil
}

// ExportDiagnostics 让用户选择保存位置，并导出日志、环境与脱敏配置。
func (s *Service) ExportDiagnostics() (ipc.ExportResult, error) {
	s.beginOp()
	defer s.endOp()
	name := "xin-skill-vault-diagnostics-" + time.Now().Format("20060102-150405") + ".zip"
	dest, err := application.Get().Dialog.SaveFile().
		SetMessage("导出诊断包").
		SetFilename(name).
		AddFilter("Zip 压缩包", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return ipc.ExportResult{}, ipc.Wrap(ipc.CodeIO, "无法打开保存对话框", err)
	}
	if strings.TrimSpace(dest) == "" {
		return ipc.ExportResult{Canceled: true}, nil
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	if err := s.writeDiagnostics(dest); err != nil {
		return ipc.ExportResult{}, err
	}
	return ipc.ExportResult{Path: dest}, nil
}

func (s *Service) writeBackup(dest string) (err error) {
	done := trackOp("backup")
	defer func() {
		args := []any{"dest", filepath.Base(dest)}
		if err != nil {
			args = append(args, "error", err)
		}
		done(args...)
	}()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建备份目录", err)
	}
	tmp := dest + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建备份文件", err)
	}
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()

	zw := zip.NewWriter(file)
	counts := s.tableCounts()
	manifest := map[string]any{
		"kind":        "backup",
		"version":     version.AppVersion,
		"schema":      s.schema,
		"createdAt":   time.Now().Format(time.RFC3339),
		"counts":      counts,
		"contains":    []string{"config.json", "data.sqlite", "prompts/"},
		"excludes":    []string{"技能正文", "日志", "缓存"},
		"restoreHint": "恢复时先退出应用，再用 data.sqlite 替换应用数据目录中的同名文件。",
	}
	if err := writeJSONEntry(zw, "manifest.json", manifest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入备份清单失败", err)
	}

	configEntry, err := s.configJSON()
	if err != nil {
		return err
	}
	if err := writeBytesEntry(zw, "config.json", configEntry); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入配置失败", err)
	}

	cacheDir := filepath.Join(s.paths.AppDir, "cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建缓存目录", err)
	}
	snapshot := filepath.Join(cacheDir, "backup-"+time.Now().Format("20060102150405")+".sqlite")
	defer os.Remove(snapshot)
	if _, err := s.conn.Exec("VACUUM INTO ?", snapshot); err != nil {
		return ipc.Wrap(ipc.CodeDB, "创建数据库快照失败", err)
	}
	if err := addFileToZip(zw, snapshot, "data.sqlite"); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入数据库快照失败", err)
	}

	root := s.paths.ExpandPath(s.promptRoot())
	if err := addTreeToZip(zw, root, "prompts", nil); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入提示词失败", err)
	}

	if err := zw.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成备份失败", err)
	}
	if err := file.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成备份失败", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "保存备份失败", err)
	}
	ok = true
	return nil
}

func (s *Service) writeDiagnostics(dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建诊断目录", err)
	}
	tmp := dest + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建诊断文件", err)
	}
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()

	zw := zip.NewWriter(file)
	manifest := map[string]any{
		"kind":      "diagnostics",
		"version":   version.AppVersion,
		"schema":    s.schema,
		"createdAt": time.Now().Format(time.RFC3339),
		"platform":  runtimeInfo(),
		"paths": map[string]string{
			"skills":  s.redactPath(s.paths.Skills),
			"data":    s.redactPath(s.paths.AppDir),
			"prompts": s.redactPath(s.paths.ExpandPath(s.promptRoot())),
		},
		"counts": s.tableCounts(),
	}
	if err := writeJSONEntry(zw, "manifest.json", manifest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入诊断清单失败", err)
	}

	redacted, err := s.redactedConfigJSON()
	if err != nil {
		return err
	}
	if err := writeBytesEntry(zw, "config.json", redacted); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入配置失败", err)
	}
	if err := s.addLogs(zw); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入日志失败", err)
	}

	if err := zw.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成诊断包失败", err)
	}
	if err := file.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成诊断包失败", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "保存诊断包失败", err)
	}
	ok = true
	return nil
}

func (s *Service) configJSON() ([]byte, error) {
	if raw, err := os.ReadFile(s.paths.ConfigFile); err == nil {
		return raw, nil
	}
	return json.MarshalIndent(s.configSnapshot(), "", "  ")
}

func (s *Service) redactedConfigJSON() ([]byte, error) {
	cfg := s.configSnapshot()
	for i := range cfg.MarketSources {
		cfg.MarketSources[i].URL = redactURL(cfg.MarketSources[i].URL)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	// 配置里存的是本机绝对路径，带用户名；诊断包要能发给别人看。
	return []byte(s.redactText(string(data))), nil
}

// redactPath 把家目录前缀换成 ~，其余保持不变。
func (s *Service) redactPath(p string) string {
	home := s.paths.Home
	if home == "" || p == "" {
		return p
	}
	if strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// redactText 把一段文本里出现的家目录全部换成 ~。
func (s *Service) redactText(text string) string {
	if s.paths.Home == "" {
		return text
	}
	return strings.ReplaceAll(text, s.paths.Home, "~")
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func (s *Service) addLogs(zw *zip.Writer) error {
	logsDir := filepath.Join(s.paths.AppDir, "logs")
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	type logFile struct {
		name string
		mod  time.Time
		size int64
	}
	files := make([]logFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, logFile{entry.Name(), info.ModTime(), info.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })

	const maxLogs = 7
	const maxBytes = 20 << 20
	var total int64
	for i, file := range files {
		if i >= maxLogs || total+file.size > maxBytes {
			break
		}
		total += file.size
		// 日志原样拷贝会把家目录带出去，读进来替换后再写。
		body, err := os.ReadFile(filepath.Join(logsDir, file.name))
		if err != nil {
			return err
		}
		if err := writeBytesEntry(zw, "logs/"+file.name, []byte(s.redactText(string(body)))); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) tableCounts() map[string]int {
	tables := []string{"skills", "skill_agents", "agents", "projects", "project_skills", "project_skill_agents", "project_distributions", "prompts", "prompt_versions", "skill_notes"}
	counts := make(map[string]int, len(tables))
	for _, table := range tables {
		var n int
		if err := s.conn.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err == nil {
			counts[table] = n
		}
	}
	return counts
}

func writeJSONEntry(zw *zip.Writer, name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeBytesEntry(zw, name, raw)
}

func writeBytesEntry(zw *zip.Writer, name string, raw []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func addFileToZip(zw *zip.Writer, source, name string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(name)
	header.Method = zip.Deflate
	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(w, file)
	return err
}

// addTreeToZip 把目录内容写入 zip；skip 返回 true 的路径会被跳过。
func addTreeToZip(zw *zip.Writer, root, prefix string, skip func(path string, entry os.DirEntry) bool) error {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", root)
	}
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		if skip != nil && skip(path, entry) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return addFileToZip(zw, path, filepath.ToSlash(filepath.Join(prefix, rel)))
	})
}

func runtimeInfo() map[string]string {
	host, _ := os.Hostname()
	return map[string]string{
		"os":       runtime.GOOS,
		"arch":     runtime.GOARCH,
		"go":       runtime.Version(),
		"hostname": host,
	}
}
