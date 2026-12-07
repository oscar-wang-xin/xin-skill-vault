package vault

import (
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestListProjectsBulkRelations(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	for _, slug := range []string{"bulk-a", "bulk-b"} {
		writeSkill(t, filepath.Join(paths.Skills, slug), slug, slug)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "First", Path: filepath.Join(home, "p1")})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Second", Path: filepath.Join(home, "p2")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(first.ID, []string{"claude-code", "cursor"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(second.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(first.ID, []ipc.ProjectSkillDTO{
		{SkillID: "sk_bulk-a", Mode: "copy", Agents: []string{"cursor"}},
		{SkillID: "sk_bulk-b", Mode: "link", Agents: []string{"claude-code", "cursor"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(second.ID, []ipc.ProjectSkillDTO{
		{SkillID: "sk_bulk-a", Mode: "link", Agents: []string{"claude-code"}},
	}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListProjects()
	if err != nil || len(list) != 2 {
		t.Fatalf("projects = %+v, err = %v", list, err)
	}
	byName := map[string]ipc.ProjectDTO{}
	for _, project := range list {
		byName[project.Name] = project
	}
	if got := byName["First"]; len(got.Agents) != 2 || len(got.Skills) != 2 || len(got.Skills[1].Agents) != 2 {
		t.Fatalf("first relations = %+v", got)
	}
	if got := byName["Second"]; len(got.Agents) != 1 || len(got.Skills) != 1 || got.Skills[0].Mode != "link" {
		t.Fatalf("second relations = %+v", got)
	}
}
