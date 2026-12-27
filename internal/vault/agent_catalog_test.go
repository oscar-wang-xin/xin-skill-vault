package vault

import (
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestGetAgentCatalogDetectedEnabledAndResidual(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	catalog := svc.GetAgentCatalog()
	if len(catalog) == 0 {
		t.Fatal("empty catalog")
	}
	for _, item := range catalog {
		if item.Detected && item.Residual {
			t.Fatalf("%s cannot be both detected and residual", item.ID)
		}
		if item.Enabled != item.Detected {
			t.Fatalf("%s: default enabled=%v should follow detected=%v", item.ID, item.Enabled, item.Detected)
		}
	}

	// 用户的停用覆盖不应被每次扫描重置。
	if err := svc.SaveAgentDirState(ipc.AgentDirStateDTO{
		User:      []ipc.AgentDirDTO{},
		Overrides: map[string]map[string]any{"claude-code": {"enabled": false}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, item := range svc.GetAgentCatalog() {
		if item.ID == "claude-code" && item.Enabled {
			t.Fatal("disabled override should be respected")
		}
	}

	// 用户手动启用残留目录后，同样应保持启用。
	if err := svc.SaveAgentDirState(ipc.AgentDirStateDTO{
		User:      []ipc.AgentDirDTO{},
		Overrides: map[string]map[string]any{"agents": {"enabled": true}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, item := range svc.GetAgentCatalog() {
		if item.ID == "agents" && !item.Enabled {
			t.Fatal("enabled override should be respected")
		}
	}
}
