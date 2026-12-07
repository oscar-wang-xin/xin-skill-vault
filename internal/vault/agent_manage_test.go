package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

func TestAgentSkillDisableIsLocalAndReversible(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "agent copy")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if err := svc.SetAgentSkillEnabled(ipc.AgentSkillToggleRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha", Enabled: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("active agent skill should be moved away: %v", err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, agentDisabledDir, "alpha", "SKILL.md")); err != nil {
		t.Fatalf("disabled agent skill missing: %v", err)
	}

	scan, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "demo", Name: "Demo", Path: agentRoot}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Entries) != 1 || !scan.Entries[0].Disabled || scan.Entries[0].Status == "invalid" {
		t.Fatalf("disabled entry not reported: %+v", scan.Entries)
	}

	if err := svc.SetAgentSkillEnabled(ipc.AgentSkillToggleRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "alpha", "SKILL.md")); err != nil {
		t.Fatalf("agent skill should be enabled again: %v", err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, agentDisabledDir, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("disabled copy should be gone after enabling: %v", err)
	}
}

func TestDeleteAgentSkillOnlyRemovesAgentCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "active"), "active", "active")
	writeSkill(t, filepath.Join(agentRoot, agentDisabledDir, "disabled"), "disabled", "disabled")
	writeSkill(t, filepath.Join(paths.Skills, "active"), "active", "vault")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if _, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "active",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "active")); !os.IsNotExist(err) {
		t.Fatalf("agent copy should be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "active", "SKILL.md")); err != nil {
		t.Fatalf("vault source should remain untouched: %v", err)
	}

	if _, err := svc.DeleteAgentSkill(ipc.AgentSkillDeleteRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "disabled", Disabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, agentDisabledDir, "disabled")); !os.IsNotExist(err) {
		t.Fatalf("disabled copy should be deleted: %v", err)
	}
}

func TestScanClassifiesInvalidAndForeignLinks(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	brokenSource := filepath.Join(home, "gone")
	writeSkill(t, brokenSource, "broken", "gone")
	if err := fsx.LinkDir(brokenSource, filepath.Join(agentRoot, "broken"), "junction"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(brokenSource); err != nil {
		t.Fatal(err)
	}

	foreignSource := filepath.Join(home, "external")
	writeSkill(t, foreignSource, "foreign", "external")
	if err := fsx.LinkDir(foreignSource, filepath.Join(agentRoot, "foreign"), "junction"); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	scan, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "demo", Name: "Demo", Path: agentRoot}},
	})
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, entry := range scan.Entries {
		status[entry.Slug] = entry.Status
	}
	if status["broken"] != "invalid" {
		t.Fatalf("broken link should be invalid: %+v", scan.Entries)
	}
	if status["foreign"] != "foreign-link" {
		t.Fatalf("foreign link should be foreign-link: %+v", scan.Entries)
	}
}

func TestRepairAgentLinkRepointsToVaultSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	vaultSkill := filepath.Join(paths.Skills, "alpha")
	writeSkill(t, vaultSkill, "alpha", "vault")
	gone := filepath.Join(home, "old-alpha")
	writeSkill(t, gone, "alpha", "old")
	if err := fsx.LinkDir(gone, filepath.Join(agentRoot, "alpha"), "junction"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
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
	if err := svc.RepairAgentLink(ipc.AgentSkillRepairLinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha",
	}); err != nil {
		t.Fatal(err)
	}
	if !fsx.IsLinkTo(filepath.Join(agentRoot, "alpha"), vaultSkill) {
		t.Fatal("invalid link should be repointed to the vault skill")
	}
}

func TestLinkAgentSkillReplacesLocalCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	vaultSkill := filepath.Join(paths.Skills, "alpha")
	writeSkill(t, vaultSkill, "alpha", "vault")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "local")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.LinkAgentSkill(ipc.AgentSkillLinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha",
	}); err != nil {
		t.Fatal(err)
	}
	if !fsx.IsLinkTo(filepath.Join(agentRoot, "alpha"), vaultSkill) {
		t.Fatal("local copy should be replaced by a vault link")
	}
}

func TestUnlinkAgentSkillCopyAndDelete(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	vaultSkill := filepath.Join(paths.Skills, "alpha")
	writeSkill(t, vaultSkill, "alpha", "vault")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsx.LinkDir(vaultSkill, filepath.Join(agentRoot, "alpha"), "junction"); err != nil {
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

	if err := svc.UnlinkAgentSkill(ipc.AgentSkillUnlinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha", Mode: "copy",
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(agentRoot, "alpha"))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("unlink copy should leave a real directory: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "alpha", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	if err := svc.LinkAgentSkill(ipc.AgentSkillLinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UnlinkAgentSkill(ipc.AgentSkillUnlinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha", Mode: "delete",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(agentRoot, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("unlink delete should remove the link: %v", err)
	}
}

func TestUnlinkAgentSkillFindsTargetWhenDisabledFlagIsStale(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	vaultSkill := filepath.Join(paths.Skills, "alpha")
	writeSkill(t, vaultSkill, "alpha", "vault")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsx.LinkDir(vaultSkill, filepath.Join(agentRoot, "alpha"), "junction"); err != nil {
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

	// 列表来自旧扫描：disabled=true，但真实链接在启用目录。
	if err := svc.UnlinkAgentSkill(ipc.AgentSkillUnlinkRequest{
		AgentID: "demo", AgentName: "Demo", AgentPath: agentRoot, Slug: "alpha",
		Disabled: true, Mode: "copy",
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(agentRoot, "alpha"))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("stale disabled flag should still unlink the real target: %v %v", info, err)
	}
}

func TestScanAgentDirEntryCarriesAgentPath(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "alpha"), "alpha", "agent")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	res, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "demo", Name: "Demo", Path: agentRoot}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || !samePath(res.Entries[0].AgentPath, agentRoot) {
		t.Fatalf("entry agent path = %+v", res.Entries)
	}
}
