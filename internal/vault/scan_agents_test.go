package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

func TestScanAgentDirsReportsDifferences(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	for _, slug := range []string{"alpha", "beta"} {
		dir := filepath.Join(paths.Skills, slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: " + slug + "\ndescription: " + slug + "\n---\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	skills, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 2)
	for _, skill := range skills {
		if skill.Slug == "alpha" || skill.Slug == "beta" {
			ids = append(ids, skill.ID)
		}
	}
	agentDir := filepath.Join(home, "agent-skills")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: ids,
		Targets:  []ipc.DistributeTarget{{ID: "test-agent", Name: "Test Agent", Path: agentDir}},
		Mode:     "copy",
	}); err != nil {
		t.Fatal(err)
	}
	// alpha 被外部修改；beta 被删除；gamma 只在 Agent 目录里。
	if err := os.WriteFile(filepath.Join(agentDir, "alpha", "SKILL.md"), []byte("---\nname: alpha\ndescription: changed\n---\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(agentDir, "beta")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(agentDir, "gamma"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "gamma", "SKILL.md"), []byte("---\nname: gamma\ndescription: gamma\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{Targets: []ipc.ScanTarget{{ID: "test-agent", Name: "Test Agent", Path: agentDir}}})
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, finding := range result.Findings {
		statuses[finding.Slug] = finding.Status
	}
	if statuses["alpha"] != "changed" || statuses["beta"] != "missing" || statuses["gamma"] != "unmanaged" {
		t.Fatalf("unexpected statuses: %+v", statuses)
	}
	if result.Scanned != 2 || result.Same != 0 || len(result.Entries) != 2 {
		t.Fatalf("scanned/same/entries = %d/%d/%d", result.Scanned, result.Same, len(result.Entries))
	}
	entries := map[string]ipc.AgentDirEntry{}
	for _, entry := range result.Entries {
		entries[entry.Slug] = entry
	}
	if entries["gamma"].Kind != "dir" || entries["gamma"].Managed || entries["gamma"].Linked {
		t.Fatalf("unmanaged entry = %+v", entries["gamma"])
	}
	if entries["alpha"].Status != "changed" || !entries["alpha"].Managed {
		t.Fatalf("changed entry = %+v", entries["alpha"])
	}
}

func TestScanAgentDirsReadsLinkedSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "linked-scan"), "linked-scan", "linked-scan")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	agentDir := filepath.Join(home, "linked-agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsx.LinkDir(filepath.Join(paths.Skills, "linked-scan"), filepath.Join(agentDir, "linked-scan"), "junction"); err != nil {
		t.Skipf("directory link unavailable: %v", err)
	}
	lib, _ := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	linkMeta, _ := fsx.ReadSkill(filepath.Join(agentDir, "linked-scan"))
	for _, x := range lib {
		t.Logf("lib slug=%s hash=%s size=%d", x.Slug, x.ContentHash, x.SizeBytes)
	}
	t.Logf("link hash=%s size=%d", linkMeta.Hash, linkMeta.SizeBytes)
	result, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{Targets: []ipc.ScanTarget{{ID: "linked-agent", Name: "Linked", Path: agentDir}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Scanned != 1 || result.Same != 1 || len(result.Errors) != 0 || len(result.Findings) != 0 {
		t.Fatalf("linked scan = %+v", result)
	}
	if len(result.Entries) != 1 || !result.Entries[0].Linked || result.Entries[0].Kind != "link" || result.Entries[0].Status != "linked" {
		t.Fatalf("linked entry = %+v", result.Entries)
	}
}

func TestScanAgentDirsReconcilesSkillRelations(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	skillDir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: alpha\ndescription: alpha\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	agentDir := filepath.Join(home, "agent-skills")
	if err := fsx.CopyDir(skillDir, filepath.Join(agentDir, "alpha")); err != nil {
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

	target := ipc.ScanTarget{ID: "test-agent", Name: "Test Agent", Path: agentDir}
	if _, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{Targets: []ipc.ScanTarget{target}}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].Agents) != 1 || list[0].Agents[0] != target.ID {
		t.Fatalf("scan should discover agent relation: %+v", list)
	}

	if err := os.RemoveAll(filepath.Join(agentDir, "alpha")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{Targets: []ipc.ScanTarget{target}}); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].Agents) != 0 {
		t.Fatalf("scan should remove stale agent relation: %+v", list)
	}
}

// Agent 已装但技能目录还没建时，扫描按空目录处理，不报错。
func TestScanAgentDirsToleratesMissingDir(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	agentRoot := filepath.Join(home, ".missing-agent")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	// 只建配置根，不建 skills 子目录。
	target := ipc.ScanTarget{ID: "demo", Name: "Demo", Path: filepath.Join(agentRoot, "skills")}
	result, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{Targets: []ipc.ScanTarget{target}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("missing skills dir should not be an error: %+v", result.Errors)
	}
	if len(result.Entries) != 0 {
		t.Fatalf("missing skills dir should yield no entries: %+v", result.Entries)
	}
}
