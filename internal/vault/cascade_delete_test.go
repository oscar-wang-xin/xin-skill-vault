package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 删除真实目录时，要把其他 Agent 里指向它的快捷方式一起清掉并回报。
func TestDeleteDirectoryCascadesAgentLinks(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	ownerRoot := filepath.Join(home, "agent-owner")
	linkedRoot := filepath.Join(home, "agent-linked")

	realDir := filepath.Join(ownerRoot, "shared")
	writeSkill(t, realDir, "shared", "agent")
	if err := os.MkdirAll(linkedRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(linkedRoot, "shared")
	if err := fsx.LinkDir(realDir, linkPath, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}
	if !isLinkPath(linkPath) {
		t.Fatal("expected a link")
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	// 建立“技能库里有同名技能 + 两个 Agent 都分发过”的前提。
	writeSkill(t, filepath.Join(paths.Skills, "shared"), "shared", "vault")
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	for agentID, path := range map[string]string{"owner": realDir, "linked": linkPath} {
		if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)`, agentID, agentID, agentID, filepath.Dir(path)); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_shared', ?, 'link', ?, '2026-12-07T00:00:00Z')`, agentID, path); err != nil {
			t.Fatal(err)
		}
	}

	result, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "owner", AgentName: "owner", AgentPath: ownerRoot, Slug: "shared",
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(result.CascadedLinks) != 1 || !samePath(result.CascadedLinks[0], linkPath) {
		t.Fatalf("cascaded links = %v", result.CascadedLinks)
	}
	if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("linked shortcut should be gone: %v", err)
	}
	if _, err := os.Lstat(realDir); !os.IsNotExist(err) {
		t.Fatalf("deleted directory should be gone: %v", err)
	}
}

// 删除真实目录时，其他 Agent 的 copy 副本（用户自己的真实内容）绝不能被连带删掉。
func TestDeleteDirectoryKeepsCopyModeCopies(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	ownerRoot := filepath.Join(home, "agent-owner")
	copyRoot := filepath.Join(home, "agent-copy")

	realDir := filepath.Join(ownerRoot, "shared")
	writeSkill(t, realDir, "shared", "agent")
	copyDir := filepath.Join(copyRoot, "shared")
	writeSkill(t, copyDir, "shared", "agent")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	writeSkill(t, filepath.Join(paths.Skills, "shared"), "shared", "vault")
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	for agentID, entry := range map[string]struct{ root, path, mode string }{
		"owner": {ownerRoot, realDir, "copy"},
		"peer":  {copyRoot, copyDir, "copy"},
	} {
		if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)`, agentID, agentID, agentID, entry.root); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_shared', ?, ?, ?, '2026-12-07T00:00:00Z')`, agentID, entry.mode, entry.path); err != nil {
			t.Fatal(err)
		}
	}

	result, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "owner", AgentName: "owner", AgentPath: ownerRoot, Slug: "shared",
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(result.CascadedLinks) != 0 {
		t.Fatalf("copy copies must not cascade, got %v", result.CascadedLinks)
	}
	// 另一个 Agent 的副本必须原样留着（内容也是用户自己的）。
	if _, err := os.Stat(filepath.Join(copyDir, "SKILL.md")); err != nil {
		t.Fatalf("other agent copy was removed: %v", err)
	}
	if _, err := os.Lstat(realDir); !os.IsNotExist(err) {
		t.Fatalf("deleted directory should be gone: %v", err)
	}
}

// link 模式下但链接指向别处（比如技能库）时，不能跟着删掉：它不是这条目录的下游。
func TestDeleteDirectorySkipsLinksPointingElsewhere(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	ownerRoot := filepath.Join(home, "agent-owner")
	linkedRoot := filepath.Join(home, "agent-linked")

	realDir := filepath.Join(ownerRoot, "shared")
	writeSkill(t, realDir, "shared", "agent")
	vaultDir := filepath.Join(paths.Skills, "shared")
	writeSkill(t, vaultDir, "shared", "vault")
	if err := os.MkdirAll(linkedRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(linkedRoot, "shared")
	if err := fsx.LinkDir(vaultDir, linkPath, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	for agentID, entry := range map[string]struct{ root, path string }{
		"owner":  {ownerRoot, realDir},
		"linked": {linkedRoot, linkPath},
	} {
		if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)`, agentID, agentID, agentID, entry.root); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_shared', ?, 'link', ?, '2026-12-07T00:00:00Z')`, agentID, entry.path); err != nil {
			t.Fatal(err)
		}
	}

	result, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "owner", AgentName: "owner", AgentPath: ownerRoot, Slug: "shared",
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(result.CascadedLinks) != 0 {
		t.Fatalf("links to the library must not cascade, got %v", result.CascadedLinks)
	}
	if len(result.Errors) == 0 {
		t.Fatal("skipped link should be reported to the caller")
	}
	if _, err := os.Lstat(linkPath); err != nil {
		t.Fatalf("link pointing elsewhere was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "SKILL.md")); err != nil {
		t.Fatalf("library copy was damaged: %v", err)
	}
}

// 目标目录删不掉时，其他 Agent 的链接与分发记录必须原样保留：级联只能在
// 目标真的删掉之后发生，否则一次失败的删除会把还生效的链接一起带走。
func TestDeleteDirectoryKeepsLinksWhenRemovalFails(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	ownerRoot := filepath.Join(home, "agent-owner")
	linkedRoot := filepath.Join(home, "agent-linked")

	realDir := filepath.Join(ownerRoot, "shared")
	writeSkill(t, realDir, "shared", "agent")
	if err := os.MkdirAll(linkedRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(linkedRoot, "shared")
	if err := fsx.LinkDir(realDir, linkPath, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	writeSkill(t, filepath.Join(paths.Skills, "shared"), "shared", "vault")
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	for agentID, path := range map[string]string{"owner": realDir, "linked": linkPath} {
		if _, err := svc.conn.Exec(`
INSERT INTO agents (id, name, short, path, kind, enabled, detected, writable)
VALUES (?, ?, ?, ?, 'user', 1, 1, 1)`, agentID, agentID, agentID, filepath.Dir(path)); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.conn.Exec(`
INSERT INTO skill_agents (skill_id, agent_id, mode, target_path, installed_at)
VALUES ('sk_shared', ?, 'link', ?, '2026-12-07T00:00:00Z')`, agentID, path); err != nil {
			t.Fatal(err)
		}
	}

	// 把目标目录本身列入受保护目录，让 removeAgentSkillPath 失败，
	// 模拟 Windows 上「目录里有文件被占用」的常见情形。
	removableGuard.mu.RLock()
	prev := append([]string(nil), removableGuard.paths...)
	removableGuard.mu.RUnlock()
	setRemovableGuard(realDir)
	defer setRemovableGuard(prev...)

	if _, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "owner", AgentName: "owner", AgentPath: ownerRoot, Slug: "shared",
	}); err == nil {
		t.Fatal("expected the failing removal to surface an error")
	}

	if _, err := os.Lstat(linkPath); err != nil {
		t.Fatalf("the other agent's link must survive a failed delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(realDir, "SKILL.md")); err != nil {
		t.Fatalf("the target directory must be untouched: %v", err)
	}
	var rows int
	if err := svc.conn.QueryRow(
		"SELECT COUNT(*) FROM skill_agents WHERE agent_id = ?", "linked").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("the peer distribution row must survive a failed delete, got %d rows", rows)
	}
}

// 删除链接时不应级联任何东西。
func TestDeleteLinkDoesNotCascade(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	source := filepath.Join(home, "real")
	writeSkill(t, source, "solo", "agent")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(agentRoot, "solo")
	if err := fsx.LinkDir(source, linkPath, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	result, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "demo", AgentName: "demo", AgentPath: agentRoot, Slug: "solo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.CascadedLinks) != 0 {
		t.Fatalf("deleting a link must not cascade, got %v", result.CascadedLinks)
	}
	if _, err := os.Stat(filepath.Join(source, "SKILL.md")); err != nil {
		t.Fatalf("link target was damaged: %v", err)
	}
}
