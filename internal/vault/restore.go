package vault

import (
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
	if err := validateRestoreDB(filepath.Join(staging, "data.sqlite")); err != nil {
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
	if err := validateRestoreDB(pendingDB); err != nil {
		return err
	}
	newCfg, err := config.Load(pendingConfig, paths.Prompts)
	if err != nil {
		return fmt.Errorf("pending restore config invalid: %w", err)
	}
	promptRoot := paths.ExpandPath(newCfg.PromptRoot)
	if promptRoot == "" {
		promptRoot = paths.Prompts
	}
	if promptRoot == paths.Home || within(promptRoot, paths.AppDir) || within(paths.AppDir, promptRoot) {
		return errors.New("提示词根目录不能是用户主目录或应用数据目录")
	}
	if within(paths.Skills, promptRoot) || within(promptRoot, paths.Skills) {
		return errors.New("提示词根目录不能与技能库重叠")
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
	if err := validateRestoreDB(stageDB); err != nil {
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
	dbName := filepath.Base(paths.DBFile)
	for _, name := range []string{dbName, dbName + "-wal", dbName + "-shm"} {
		src := filepath.Join(paths.AppDir, name)
		if _, err := os.Lstat(src); err == nil {
			if err := moveFileTo(src, filepath.Join(backupDir, name)); err != nil {
				if name == dbName {
					return fmt.Errorf("backup current db: %w", err)
				}
			}
			if name == dbName {
				movedDB = true
			}
		}
	}
	if _, err := os.Lstat(paths.ConfigFile); err == nil {
		if err := moveFileTo(paths.ConfigFile, filepath.Join(backupDir, "config.json")); err != nil {
			rollback()
			return fmt.Errorf("backup current config: %w", err)
		}
		movedConfig = true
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
	if err := os.RemoveAll(pending); err != nil {
		return err
	}
	return nil
}

func validateRestoreDB(path string) error {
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
	return nil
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
