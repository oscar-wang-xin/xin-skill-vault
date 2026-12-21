package vault

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/db"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const pendingRestoreDir = "pending-restore"

type restoreManifest struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
	Schema  int    `json:"schema"`
}

// ImportBackup 选择备份 zip，校验后放到 pending-restore；下次启动时原子应用。
func (s *Service) ImportBackup() (ipc.RestoreResult, error) {
	s.beginOp()
	defer s.endOp()
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("导入 Xin Skill Vault 备份").
		AddFilter("Zip 备份", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return ipc.RestoreResult{}, ipc.Wrap(ipc.CodeIO, "无法打开备份文件", err)
	}
	if strings.TrimSpace(path) == "" {
		return ipc.RestoreResult{}, nil
	}
	staging := filepath.Join(s.paths.AppDir, "cache", "restore-stage-"+time.Now().Format("20060102-150405.000000000"))
	if _, err := fsx.ExtractZip(path, staging, fsx.DefaultZipLimits); err != nil {
		return ipc.RestoreResult{}, ipc.Wrap(ipc.CodeZipUnsafe, "解压备份失败", err)
	}
	defer os.RemoveAll(staging)

	manifestFile := filepath.Join(staging, "manifest.json")
	raw, err := os.ReadFile(manifestFile)
	if err != nil {
		return ipc.RestoreResult{}, ipc.NewError(ipc.CodeParse, "备份缺少 manifest.json")
	}
	var manifest restoreManifest
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Kind != "backup" {
		return ipc.RestoreResult{}, ipc.NewError(ipc.CodeParse, "不是有效的技能库备份")
	}
	if manifest.Schema > s.schema {
		return ipc.RestoreResult{}, ipc.NewError(ipc.CodeUnsupported, "备份来自更高版本的技能库")
	}
	if _, err := os.Stat(filepath.Join(staging, "data.sqlite")); err != nil {
		return ipc.RestoreResult{}, ipc.NewError(ipc.CodeParse, "备份缺少 data.sqlite")
	}
	if _, err := os.Stat(filepath.Join(staging, "config.json")); err != nil {
		return ipc.RestoreResult{}, ipc.NewError(ipc.CodeParse, "备份缺少 config.json")
	}
	if err := validateRestoreDB(filepath.Join(staging, "data.sqlite"), s.paths); err != nil {
		return ipc.RestoreResult{}, err
	}

	pending := filepath.Join(s.paths.AppDir, "cache", pendingRestoreDir)
	_ = os.RemoveAll(pending)
	if err := os.Rename(staging, pending); err != nil {
		return ipc.RestoreResult{}, ipc.Wrap(ipc.CodeIO, "暂存备份失败", err)
	}
	s.audit("backup.import", "", "", "backup staged for next start")
	return ipc.RestoreResult{Path: path, RestartRequired: true}, nil
}

// applyPendingRestore 在数据库打开前应用 pending-restore。
//
// 恢复顺序：校验新数据 → 备份现有数据 → 替换数据库/配置 → 覆盖提示词。
// 任一步失败都会尽力恢复旧数据库与配置，并保留 pending 目录供下次重试。
func applyPendingRestore(paths appdir.Paths) error {
	pending := filepath.Join(paths.AppDir, "cache", pendingRestoreDir)
	manifestPath := filepath.Join(pending, "manifest.json")
	if _, err := os.Stat(manifestPath); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var manifest restoreManifest
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Kind != "backup" {
		return errors.New("pending restore manifest invalid")
	}
	pendingDB := filepath.Join(pending, "data.sqlite")
	pendingConfig := filepath.Join(pending, "config.json")
	if err := validateRestoreDB(pendingDB, paths); err != nil {
		return err
	}
	newCfg, err := config.Load(pendingConfig, paths.Prompts)
	if err != nil {
		return fmt.Errorf("pending restore config invalid: %w", err)
	}
	promptRoot, err := safePromptRoot(paths, newCfg.PromptRoot, true)
	if err != nil {
		return fmt.Errorf("提示词根目录不安全：%w", err)
	}
	// 提示词目录可能是指向别处的链接。清空它时只清真实目录，否则 RemoveAll
	// 会穿过链接把目标位置的内容一起删掉。
	if resolved := resolveDirLink(promptRoot); resolved != "" {
		promptRoot = resolved
	}

	// 先准备替换文件。替换前不碰现有数据。
	stageDB := filepath.Join(paths.AppDir, "cache", "restore-db-"+time.Now().Format("20060102150405.000000000"))
	stageConfig := filepath.Join(paths.AppDir, "cache", "restore-config-"+time.Now().Format("20060102150405.000000000"))
	defer os.Remove(stageDB)
	defer os.Remove(stageConfig)
	if err := fsx.CopyFile(pendingDB, stageDB, 0o600); err != nil {
		return fmt.Errorf("stage restore db: %w", err)
	}
	if err := fsx.CopyFile(pendingConfig, stageConfig, 0o600); err != nil {
		return fmt.Errorf("stage restore config: %w", err)
	}
	if err := validateRestoreDB(stageDB, paths); err != nil {
		return err
	}

	backupDir := filepath.Join(paths.AppDir, "trash", "restore-"+time.Now().Format("20060102-150405.000000000"))
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return err
	}

	// 提示词先完整复制到回收站，复制失败时不开始替换。
	oldPrompts := filepath.Join(backupDir, "prompts")
	hadPrompts := false
	if info, statErr := os.Stat(promptRoot); statErr == nil && info.IsDir() {
		if err := fsx.CopyDir(promptRoot, oldPrompts); err != nil {
			return fmt.Errorf("backup current prompts: %w", err)
		}
		hadPrompts = true
	}

	movedDB := false
	movedConfig := false
	rollback := func() {
		_ = os.Remove(paths.DBFile)
		_ = os.Remove(paths.DBFile + "-wal")
		_ = os.Remove(paths.DBFile + "-shm")
		if movedDB {
			dbName := filepath.Base(paths.DBFile)
			_ = os.Rename(filepath.Join(backupDir, dbName), paths.DBFile)
			_ = os.Rename(filepath.Join(backupDir, dbName+"-wal"), paths.DBFile+"-wal")
			_ = os.Rename(filepath.Join(backupDir, dbName+"-shm"), paths.DBFile+"-shm")
		}
		_ = os.Remove(paths.ConfigFile)
		if movedConfig {
			_ = os.Rename(filepath.Join(backupDir, "config.json"), paths.ConfigFile)
		}
		if hadPrompts {
			_ = os.RemoveAll(promptRoot)
			_ = fsx.CopyDir(oldPrompts, promptRoot)
		} else {
			_ = os.RemoveAll(promptRoot)
		}
	}

	// 把当前数据库与配置移入回收站；同盘 rename，跨盘退回复制。
	//
	// 主库、-wal、-shm 三个都要移走：只移走主库会把属于旧库的 WAL 留在原地，
	// 紧接着新快照被 rename 成 data.sqlite，下一次启动 SQLite 就会拿旧 WAL
	// 去回放新库（轻则启动报错，重则把旧页写回恢复后的数据）。所以任一个
	// 移不动都算失败，宁可中止也不能带着旧 WAL 切换。
	dbName := filepath.Base(paths.DBFile)
	for _, name := range []string{dbName, dbName + "-wal", dbName + "-shm"} {
		src := filepath.Join(paths.AppDir, name)
		if _, err := os.Lstat(src); err != nil {
			if name == dbName {
				if !os.IsNotExist(err) {
					return fmt.Errorf("backup current db: %w", err)
				}
			}
			continue
		}
		if err := moveFileTo(src, filepath.Join(backupDir, name)); err != nil {
			if name == dbName {
				return fmt.Errorf("backup current db: %w", err)
			}
			rollback()
			return fmt.Errorf("backup current %s: %w", name, err)
		}
		if name == dbName {
			movedDB = true
		}
	}
	if _, err := os.Lstat(paths.ConfigFile); err == nil {
		if err := moveFileTo(paths.ConfigFile, filepath.Join(backupDir, "config.json")); err != nil {
			rollback()
			return fmt.Errorf("backup current config: %w", err)
		}
		movedConfig = true
	}

	// 新库落位前最后确认一次没有残留的 WAL/SHM：它们属于被替换的旧库，
	// 留下来会被新库当成自己的日志回放。
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(paths.DBFile + suffix); err != nil && !os.IsNotExist(err) {
			rollback()
			return fmt.Errorf("remove stale %s: %w", dbName+suffix, err)
		}
	}

	if err := os.Rename(stageDB, paths.DBFile); err != nil {
		rollback()
		return fmt.Errorf("replace db: %w", err)
	}
	if err := os.Rename(stageConfig, paths.ConfigFile); err != nil {
		rollback()
		return fmt.Errorf("replace config: %w", err)
	}

	// 提示词必须是“替换”而不是叠加：先移走当前目录，再复制备份内容。
	pendingPrompts := filepath.Join(pending, "prompts")
	hasPendingPrompts := false
	if info, statErr := os.Stat(pendingPrompts); statErr == nil && info.IsDir() {
		hasPendingPrompts = true
	}
	if err := os.RemoveAll(promptRoot); err != nil {
		rollback()
		return fmt.Errorf("clear current prompts: %w", err)
	}
	if err := os.MkdirAll(promptRoot, 0o700); err != nil {
		rollback()
		return fmt.Errorf("create prompt root: %w", err)
	}
	if hasPendingPrompts {
		if err := copyTreeOverlay(pendingPrompts, promptRoot); err != nil {
			rollback()
			return fmt.Errorf("restore prompts: %w", err)
		}
	}
	// 先改名再删：pending 还留在原地时，下次启动会再整套应用一遍
	// （再删一遍提示词、再回滚一次 DB），把用户恢复后新增的数据反复覆盖。
	// 改名成功即表示「这次恢复已经应用过」，删除失败也不会再被认作待恢复。
	applied := pending + ".applied-" + time.Now().Format("20060102-150405.000000000")
	if err := os.Rename(pending, applied); err != nil {
		return fmt.Errorf("retire pending restore: %w", err)
	}
	if err := os.RemoveAll(applied); err != nil {
		return fmt.Errorf("clean applied restore: %w", err)
	}
	return nil
}

func validateRestoreDB(path string, paths appdir.Paths) error {
	conn, err := db.Open(path)
	if err != nil {
		return ipc.Wrap(ipc.CodeParse, "备份数据库无法打开", err)
	}
	defer conn.Close()
	var integrity string
	if err := conn.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		return ipc.Wrap(ipc.CodeDB, "备份数据库完整性检查失败", err)
	}
	if integrity != "ok" {
		return ipc.NewError(ipc.CodeParse, "备份数据库完整性检查未通过")
	}
	if _, err := db.SchemaVersion(conn); err != nil {
		return ipc.Wrap(ipc.CodeDB, "备份数据库版本读取失败", err)
	}
	if err := validateRestorePaths(conn, paths); err != nil {
		return ipc.Wrap(ipc.CodeParse, "备份包含不安全的路径，已拒绝恢复", err)
	}
	return nil
}

func validateRestorePaths(conn *sql.DB, paths appdir.Paths) error {
	queryPaths := func(query string) ([]string, error) {
		rows, err := conn.Query(query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var result []string
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, rows.Err()
	}

	if values, err := queryPaths("SELECT path FROM skills"); err != nil {
		return err
	} else {
		for _, value := range values {
			target := filepath.Clean(value)
			if !filepath.IsAbs(target) || !within(paths.Skills, target) || samePath(target, paths.Skills) {
				return fmt.Errorf("技能路径不在技能库目录内：%s", value)
			}
		}
	}

	for _, table := range []string{"agents", "projects"} {
		values, err := queryPaths("SELECT path FROM " + table)
		if err != nil {
			return err
		}
		for _, value := range values {
			target := filepath.Clean(value)
			if !filepath.IsAbs(target) || isFilesystemRoot(target) || isSystemPath(target) ||
				within(paths.Skills, target) || within(paths.AppDir, target) {
				return fmt.Errorf("备份中的 %s 路径不安全：%s", table, value)
			}
		}
	}

	rows, err := conn.Query(`
		SELECT sa.target_path, a.path, s.slug
		FROM skill_agents sa
		JOIN agents a ON a.id = sa.agent_id
		JOIN skills s ON s.id = sa.skill_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var target, root, slug string
		if err := rows.Scan(&target, &root, &slug); err != nil {
			return err
		}
		clean := filepath.Clean(target)
		if !within(filepath.Clean(root), clean) || samePath(clean, filepath.Clean(root)) ||
			filepath.Base(clean) != slug {
			return fmt.Errorf("Agent 分发路径不安全：%s", target)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	rows, err = conn.Query(`
		SELECT pd.target_path, p.path, s.slug
		FROM project_distributions pd
		JOIN projects p ON p.id = pd.project_id
		JOIN skills s ON s.id = pd.skill_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var target, root, slug string
		if err := rows.Scan(&target, &root, &slug); err != nil {
			return err
		}
		clean := filepath.Clean(target)
		if !within(filepath.Clean(root), clean) || samePath(clean, filepath.Clean(root)) ||
			filepath.Base(clean) != slug {
			return fmt.Errorf("项目分发路径不安全：%s", target)
		}
	}
	return rows.Err()
}

func moveFileTo(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := fsx.CopyFile(src, dst, 0o600); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyTreeOverlay(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return fsx.CopyFile(path, target, info.Mode().Perm())
	})
}
