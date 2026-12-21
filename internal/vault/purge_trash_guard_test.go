package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// 索引没起来时 PurgeTrash 必须先返回 CodeNotReady：
// 往下走会在 DELETE 那一步 nil 解引用，而且那时磁盘已经删掉了。
func TestPurgeTrashRequiresDB(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	disabled := filepath.Join(paths.DisabledSkills, "stale")
	writeSkill(t, disabled, "stale", "agent")

	svc := &Service{paths: paths}
	out, err := svc.PurgeTrash(ipc.PurgeTrashRequest{Names: []string{"stale"}})
	if err == nil {
		t.Fatal("expected CodeNotReady when the index is not open")
	}
	var appErr *ipc.AppError
	if !errors.As(err, &appErr) || appErr.Code != ipc.CodeNotReady {
		t.Fatalf("error = %v, want %s", err, ipc.CodeNotReady)
	}
	if len(out.Failed) != 0 || out.Removed != 0 {
		t.Fatalf("result = %+v, want zero value", out)
	}
	// 磁盘上的东西一个都不能被删。
	if _, err := os.Stat(filepath.Join(disabled, "SKILL.md")); err != nil {
		t.Fatalf("trash entry was touched: %v", err)
	}
}
