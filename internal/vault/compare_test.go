package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestCompareSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "vault")
	if err := os.WriteFile(filepath.Join(paths.Skills, "alpha", "vault.txt"), []byte("only vault\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "agent")
	if err := os.WriteFile(filepath.Join(agentRoot, "alpha", "extra.txt"), []byte("only agent\n"), 0o644); err != nil {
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

	result, err := svc.CompareSkill(ipc.CompareSkillRequest{AgentPath: agentRoot, Slug: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]ipc.CompareFile{}
	for _, file := range result.Files {
		byPath[file.Path] = file
	}
	if byPath["SKILL.md"].Status != "changed" || byPath["SKILL.md"].VaultText == "" || byPath["SKILL.md"].TargetText == "" {
		t.Fatalf("SKILL.md diff missing: %+v", byPath["SKILL.md"])
	}
	if byPath["vault.txt"].Status != "vault-only" || byPath["vault.txt"].VaultText == "" {
		t.Fatalf("vault-only mismatch: %+v", byPath["vault.txt"])
	}
	if byPath["extra.txt"].Status != "target-only" || byPath["extra.txt"].TargetText == "" {
		t.Fatalf("target-only mismatch: %+v", byPath["extra.txt"])
	}
	if result.Changed != 1 || result.VaultOnly != 1 || result.TargetOnly != 1 {
		t.Fatalf("counts: %+v", result)
	}
}
