package vault

import (
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// 扫描结果要带上分发方式与分发时间：它们来自 skill_agents，界面直接展示。
func TestScanAgentEntriesCarryDistributionHistory(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	agentRoot := filepath.Join(home, "agent-skills")
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "agent-test", Name: "Test", Path: agentRoot, Kind: "agent"}},
		Mode:     "copy",
	}); err != nil {
		t.Fatal(err)
	}

	result, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "agent-test", Name: "Test", Path: agentRoot}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, entry := range result.Entries {
		if entry.AgentID != "agent-test" || entry.Slug != "alpha" {
			continue
		}
		found = true
		if entry.Mode != "copy" {
			t.Fatalf("mode = %q, want copy", entry.Mode)
		}
		if entry.InstalledAt == "" {
			t.Fatal("installedAt 为空：分发时间没有带出来")
		}
	}
	if !found {
		t.Fatalf("扫描结果里没有 alpha：%+v", result.Entries)
	}
}

// 未入库的条目没有关系记录，字段保持为空，不能报错。
func TestScanAgentEntriesWithoutHistoryStayEmpty(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	agentRoot := filepath.Join(home, "agent-skills")
	writeSkill(t, filepath.Join(agentRoot, "loose"), "loose", "loose")
	result, err := svc.ScanAgentDirs(ipc.ScanAgentDirsRequest{
		Targets: []ipc.ScanTarget{{ID: "agent-test", Name: "Test", Path: agentRoot}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range result.Entries {
		if entry.Slug == "loose" && (entry.Mode != "" || entry.InstalledAt != "") {
			t.Fatalf("未入库条目不该有分发历史：%+v", entry)
		}
	}
}
