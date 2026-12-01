package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

func TestImportAndUpdateAgentSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "from agent")
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "original")
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	result, err := svc.ImportAgentSkill(ipc.AgentSkillRequest{AgentPath: agentRoot, Slug: "alpha"})
	if err == nil || result.SkillID != "" {
		t.Fatalf("existing skill should reject import without update: %+v, %v", result, err)
	}

	result, err = svc.ImportAgentSkill(ipc.AgentSkillRequest{AgentPath: agentRoot, Slug: "alpha", Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.SkillID == "" || result.Action != "updated" {
		t.Fatalf("unexpected result: %+v", result)
	}
	body, err := os.ReadFile(filepath.Join(paths.Skills, "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "from agent") {
		t.Fatalf("vault not updated: %s", body)
	}
	backups, err := os.ReadDir(filepath.Join(paths.AppDir, "trash"))
	count := 0
	for _, item := range backups {
		if item.Name() != ".meta" {
			count++
		}
	}
	if err != nil || count != 1 {
		t.Fatalf("expected one trash backup, got %d (%v)", count, err)
	}

	writeSkill(t, filepath.Join(agentRoot, "gamma"), "gamma", "unmanaged")
	result, err = svc.ImportAgentSkill(ipc.AgentSkillRequest{AgentPath: agentRoot, Slug: "gamma"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != "imported" || result.SkillID == "" {
		t.Fatalf("unexpected import result: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "gamma", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func writeSkill(t *testing.T, dir, name, description string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + name + "\ndescription: " + description + "\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportAgentSkillKeepAndLinkModes(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent")
	writeSkill(t, filepath.Join(agentRoot, "keep-skill"), "keep-skill", "keep-skill")
	writeSkill(t, filepath.Join(agentRoot, "link-skill"), "link-skill", "link-skill")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	keep, err := svc.ImportAgentSkill(ipc.AgentSkillRequest{
		AgentID: "demo", AgentPath: agentRoot, Slug: "keep-skill", Mode: "keep", RecordDistribution: true,
	})
	if err != nil || keep.SkillID == "" {
		t.Fatalf("keep import = %+v, err = %v", keep, err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "keep-skill", "SKILL.md")); err != nil {
		t.Fatalf("keep mode removed source: %v", err)
	}
	link, err := svc.ImportAgentSkill(ipc.AgentSkillRequest{
		AgentID: "demo", AgentPath: agentRoot, Slug: "link-skill", Mode: "link", RecordDistribution: true,
	})
	if err != nil || link.SkillID == "" {
		t.Fatalf("link import = %+v, err = %v", link, err)
	}
	library := filepath.Join(paths.Skills, "link-skill")
	if !fsx.IsLinkTo(filepath.Join(agentRoot, "link-skill"), library) {
		t.Fatal("link mode did not replace source with a library link")
	}
	if _, err := svc.ImportAgentSkill(ipc.AgentSkillRequest{
		AgentID: "demo", AgentPath: agentRoot, Slug: "link-skill", Mode: "link", Update: true, RecordDistribution: true,
	}); err != nil {
		t.Fatalf("second link import should be idempotent: %v", err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range list {
		if skill.Slug == "link-skill" && (len(skill.Agents) != 1 || skill.Agents[0] != "demo") {
			t.Fatalf("link distribution not recorded: %+v", skill)
		}
	}
}
