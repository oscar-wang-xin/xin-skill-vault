package vault

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
)

// autoBackupFixture 造一个干净的 service 与外部备份目录。
func autoBackupFixture(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.ServiceShutdown() })
	backupDir := filepath.Join(home, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	svc.cfg.BackupDir = backupDir
	return svc, backupDir
}

func countBackupZips(t *testing.T, dir string) int {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "xin-skill-vault-backup-*.zip"))
	if err != nil {
		t.Fatal(err)
	}
	return len(matches)
}

func TestAutoBackupSkipsWhenDisabled(t *testing.T) {
	svc, dir := autoBackupFixture(t)
	svc.cfg.AutoBackupDaily = false

	svc.runAutoBackup(time.Now())
	if got := countBackupZips(t, dir); got != 0 {
		t.Fatalf("开关关闭时不应备份，得到 %d 个文件", got)
	}
}

func TestAutoBackupSkipsWhenAlreadyBackedUpToday(t *testing.T) {
	svc, dir := autoBackupFixture(t)
	svc.cfg.AutoBackupDaily = true
	// 造一个今天的备份文件：今天已经备份过，不应再写第二个。
	today := time.Now().Format("20060102")
	todayFile := filepath.Join(dir, "xin-skill-vault-backup-"+today+"-030405.zip")
	if err := os.WriteFile(todayFile, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc.runAutoBackup(time.Now())
	if got := countBackupZips(t, dir); got != 1 {
		t.Fatalf("今天已有备份时不应再写，得到 %d 个文件", got)
	}
}

func TestAutoBackupWritesOncePerDay(t *testing.T) {
	svc, dir := autoBackupFixture(t)
	svc.cfg.AutoBackupDaily = true

	svc.runAutoBackup(time.Now())
	if got := countBackupZips(t, dir); got != 1 {
		t.Fatalf("首次应写出 1 个备份，得到 %d", got)
	}
	// 同一天再跑一次不应重复写。
	svc.runAutoBackup(time.Now())
	if got := countBackupZips(t, dir); got != 1 {
		t.Fatalf("同一天第二次不应再写，得到 %d", got)
	}
}
