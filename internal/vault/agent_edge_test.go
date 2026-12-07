package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 重复停用一个已经在 .disabled 里的技能应当视为成功，而不是报「没有这个技能」。
func TestDisableTwiceIsIdempotent(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "agent")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	req := ipc.AgentSkillToggleRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha", Enabled: false,
	}
	if err := svc.SetAgentSkillEnabled(req); err != nil {
		t.Fatalf("first disable failed: %v", err)
	}
	if err := svc.SetAgentSkillEnabled(req); err != nil {
		t.Fatalf("second disable should be a no-op, got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, agentDisabledDir, "alpha", "SKILL.md")); err != nil {
		t.Fatalf("disabled copy missing: %v", err)
	}
}

// 启用一个已经在启用位置的技能：不需要移动，也不应报错。
func TestEnableAlreadyEnabledIsNoOp(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "beta"), "beta", "agent")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if err := svc.SetAgentSkillEnabled(ipc.AgentSkillToggleRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "beta", Enabled: true,
	}); err != nil {
		t.Fatalf("enable on already-enabled skill should succeed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "beta", "SKILL.md")); err != nil {
		t.Fatalf("skill should stay in place: %v", err)
	}
}

// removeAgentSkillPath 遇到 junction 只能摘挂载点，不能跟随删掉源目录。
func TestRemoveAgentSkillPathKeepsLinkTarget(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "source")
	writeSkill(t, source, "gamma", "vault")
	link := filepath.Join(base, "link")
	if err := fsx.LinkDir(source, link, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}

	if err := removeAgentSkillPath(link); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("link should be gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(source, "SKILL.md")); err != nil {
		t.Fatalf("link target was damaged: %v", err)
	}
}

// moveDir 跨盘 fallback 时对链接也只摘挂载点。
func TestMoveDirDoesNotFollowLink(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "real")
	writeSkill(t, source, "delta", "vault")
	link := filepath.Join(base, "link")
	if err := fsx.LinkDir(source, link, "junction"); err != nil {
		t.Skip("link unavailable:", err)
	}
	dst := filepath.Join(base, "moved")

	if err := moveDir(link, dst); err != nil {
		t.Fatalf("move failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(source, "SKILL.md")); err != nil {
		t.Fatalf("source content was damaged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "SKILL.md")); err != nil {
		t.Fatalf("moved copy missing: %v", err)
	}
}
