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
