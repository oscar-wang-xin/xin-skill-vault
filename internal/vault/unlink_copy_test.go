package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 「复制到本目录」的语义是把技能库内容落到 Agent 目录，
// 链接被外部删掉之后也必须能成功，而不是报「没有这个技能」。
func TestUnlinkCopySucceedsWhenLinkAlreadyGone(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(paths.Skills, "ghost"), "ghost", "vault")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	// 目录完全不存在（模拟链接被外部删除或从没建成功）。
	if err := svc.UnlinkAgentSkill(ipc.AgentSkillUnlinkRequest{
		AgentID: "cherry", AgentName: "Cherry Studio", AgentPath: agentRoot,
		Slug: "ghost", Mode: "copy",
	}); err != nil {
		t.Fatalf("copy should work without an existing link: %v", err)
	}

	dest := filepath.Join(agentRoot, "ghost")
	if info, err := os.Stat(dest); err != nil || !info.IsDir() {
		t.Fatalf("local copy missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		t.Fatalf("local copy has no SKILL.md: %v", err)
	}

	var n int
	if err := svc.conn.QueryRow(
		"SELECT COUNT(*) FROM skill_agents WHERE agent_id = 'cherry' AND skill_id = 'sk_ghost'",
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("relation should be recorded as copy, got %d", n)
	}
}

// 链接正常存在时，复制仍然走「复制 + 删链接」的老路径。
func TestUnlinkCopyReplacesExistingLink(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	vaultSkill := filepath.Join(paths.Skills, "wired")
	writeSkill(t, vaultSkill, "wired", "vault")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsx.LinkDir(vaultSkill, filepath.Join(agentRoot, "wired"), "junction"); err != nil {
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

	if err := svc.UnlinkAgentSkill(ipc.AgentSkillUnlinkRequest{
		AgentID: "cherry", AgentName: "Cherry Studio", AgentPath: agentRoot,
		Slug: "wired", Mode: "copy",
	}); err != nil {
		t.Fatalf("copy over link failed: %v", err)
	}

	dest := filepath.Join(agentRoot, "wired")
	if isLinkPath(dest) {
		t.Fatal("target should be a real directory, not a link")
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		t.Fatalf("copied content missing: %v", err)
	}
	// 技能库源目录必须完好。
	if _, err := os.Stat(filepath.Join(vaultSkill, "SKILL.md")); err != nil {
		t.Fatalf("vault source was damaged: %v", err)
	}
}
