package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 目标目录不存在时，扫描要清掉残留的分发关系，避免界面显示「已分发」却无法操作。
func TestScanAgentDirsClearsRelationWhenTargetMissing(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, filepath.Join(paths.Skills, "ghost"), "ghost", "vault")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES ('cherry', 'Cherry Studio', 'CH', ?, 'user', 1, 1, 1)`, agentRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_ghost', 'cherry', 'link', ?, '2026-12-07T00:00:00Z')`,
		filepath.Join(agentRoot, "ghost")); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "cherry", Name: "Cherry Studio", Path: agentRoot}},
	}); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := svc.conn.QueryRow(
		"SELECT COUNT(*) FROM skill_agents WHERE agent_id = 'cherry' AND skill_id = 'sk_ghost'",
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("stale relation should be removed, got %d", n)
	}
}

// 停用后目标在 .disabled 下，原路径不存在，但关系必须保留。
func TestReconcileKeepsDisabledRelation(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(paths.Skills, "kept"), "kept", "vault")
	writeSkill(t, filepath.Join(agentRoot, agentDisabledDir, "kept"), "kept", "vault")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES ('demo', 'Demo', 'DE', ?, 'user', 1, 1, 1)`, agentRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_kept', 'demo', 'copy', ?, '2026-12-07T00:00:00Z')`,
		filepath.Join(agentRoot, "kept")); err != nil {
		t.Fatal(err)
	}

	if err := svc.reconcileAgentDistributions(); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := svc.conn.QueryRow(
		"SELECT COUNT(*) FROM skill_agents WHERE agent_id = 'demo' AND skill_id = 'sk_kept'",
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("disabled skill relation must be kept, got %d", n)
	}
}

// 分发写完后必须能真实读到；做不到就报错，而不是留下「只有记录没有目录」的状态。
func TestVerifyDistributionRejectsMissingTarget(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "source")
	writeSkill(t, source, "alpha", "vault")

	missing := filepath.Join(base, "missing")
	if err := verifyDistribution(missing, source, "copy"); err == nil {
		t.Fatal("expected missing target to fail verification")
	}

	copied := filepath.Join(base, "copied")
	if err := fsx.CopyDir(source, copied); err != nil {
		t.Fatal(err)
	}
	if err := verifyDistribution(copied, source, "copy"); err != nil {
		t.Fatalf("copy should verify: %v", err)
	}

	// 链接目标错误时也要拒绝。
	other := filepath.Join(base, "other")
	writeSkill(t, other, "other", "vault")
	link := filepath.Join(base, "link")
	if err := fsx.LinkDir(other, link, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}
	if err := verifyDistribution(link, source, "link"); err == nil {
		t.Fatal("expected link pointing elsewhere to fail verification")
	}
	if err := verifyDistribution(link, other, "link"); err != nil {
		t.Fatalf("valid link should verify: %v", err)
	}
}
