package vault

import (
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestAgentDirStatePersistence(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	state, err := svc.GetAgentDirState()
	if err != nil || len(state.User) != 0 || len(state.Overrides) != 0 {
		t.Fatalf("initial state = %+v, err = %v", state, err)
	}
	err = svc.SaveAgentDirState(ipc.AgentDirStateDTO{
		User:      []ipc.AgentDirDTO{{ID: "custom", Name: "Custom", Path: "~/.custom/skills", Enabled: true, Kind: "user"}},
		Overrides: map[string]map[string]any{"claude-code": {"enabled": false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err = svc.GetAgentDirState()
	if err != nil || len(state.User) != 1 || state.User[0].Name != "Custom" || state.Overrides["claude-code"]["enabled"] != false {
		t.Fatalf("saved state = %+v, err = %v", state, err)
	}
	if err := svc.SaveAgentDirState(ipc.AgentDirStateDTO{User: []ipc.AgentDirDTO{}, Overrides: map[string]map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	state, err = svc.GetAgentDirState()
	if err != nil || len(state.User) != 0 || len(state.Overrides) != 0 {
		t.Fatalf("cleared state = %+v, err = %v", state, err)
	}
}
